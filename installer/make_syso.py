"""Generate rsrc_windows_amd64.syso (x86_64 COFF .rsrc object) from ui/favicon.ico + DPI-aware Win10/11 manifest.
Zero external Go tools required; links directly with `go build` on windows/amd64.
"""
import os
import struct

HERE = os.path.dirname(os.path.abspath(__file__))
ICO_PATH = os.path.join(HERE, 'ui', 'favicon.ico')
OUT_SYSO = os.path.join(HERE, 'rsrc_windows_amd64.syso')

MANIFEST_XML = b"""<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity version="1.0.0.0" processorArchitecture="amd64" name="ProjectSol.Installer" type="win32"/>
  <description>Project Sol Installer</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
      <supportedOS Id="{1f676c76-80e1-4239-95bb-83d0f6d0da78}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
"""


def read_ico(path):
    raw = open(path, 'rb').read()
    reserved, typ, count = struct.unpack_from('<HHH', raw, 0)
    assert reserved == 0 and typ == 1 and count > 0, 'Invalid ICO header'
    images = []
    grp_entries = []
    for i in range(count):
        off = 6 + i * 16
        w, h, color_cnt, res, planes, bpp, size, img_off = struct.unpack_from('<BBBBHHII', raw, off)
        img_bytes = raw[img_off:img_off + size]
        icon_id = i + 1
        images.append((icon_id, img_bytes))
        grp_entries.append(struct.pack('<BBBBHHIH', w, h, color_cnt, res, planes or 1, bpp or 32, size, icon_id))
    grp_hdr = struct.pack('<HHH', 0, 1, count) + b''.join(grp_entries)
    return images, grp_hdr


def build_rsrc_syso(ico_path, out_path):
    images, grp_hdr = read_ico(ico_path)

    # Resource tree: type_id -> [(name_id, lang_id, data_bytes), ...]
    # Must keep integer IDs strictly sorted ascending per PE/COFF spec!
    types = {}
    types[3] = [(icon_id, 1033, data) for icon_id, data in images]   # RT_ICON
    types[14] = [(1, 1033, grp_hdr)]                                # RT_GROUP_ICON
    types[24] = [(1, 1033, MANIFEST_XML)]                           # RT_MANIFEST

    sorted_types = sorted(types.keys())
    # Calculate directory table sizes:
    # Root directory: 16 + 8 * len(sorted_types)
    root_dir_size = 16 + 8 * len(sorted_types)
    type_dirs_size = sum(16 + 8 * len(types[t]) for t in sorted_types)
    lang_dirs_size = sum(16 + 8 for t in sorted_types for _ in types[t])
    num_leaves = sum(len(types[t]) for t in sorted_types)
    data_entries_size = num_leaves * 16

    data_entries_off = root_dir_size + type_dirs_size + lang_dirs_size
    payload_off = data_entries_off + data_entries_size

    buf = bytearray(payload_off)
    relocs = []

    def write_dir_hdr(offset, n_id):
        struct.pack_into('<IIHHHH', buf, offset, 0, 0, 0, 0, 0, n_id)

    write_dir_hdr(0, len(sorted_types))
    cur_type_dir = root_dir_size
    cur_lang_dir = root_dir_size + type_dirs_size
    cur_data_entry = data_entries_off

    for idx_t, t_id in enumerate(sorted_types):
        items = sorted(types[t_id], key=lambda x: x[0])
        # Root entry -> Type subdir (high bit 0x80000000)
        struct.pack_into('<II', buf, 16 + idx_t * 8, t_id, 0x80000000 | cur_type_dir)
        write_dir_hdr(cur_type_dir, len(items))

        for idx_n, (n_id, lang_id, data_bytes) in enumerate(items):
            # Type entry -> Lang subdir
            struct.pack_into('<II', buf, cur_type_dir + 16 + idx_n * 8, n_id, 0x80000000 | cur_lang_dir)
            write_dir_hdr(cur_lang_dir, 1)
            # Lang entry -> IMAGE_RESOURCE_DATA_ENTRY (no high bit)
            struct.pack_into('<II', buf, cur_lang_dir + 16, lang_id, cur_data_entry)

            # Align payload to 4 bytes
            while len(buf) % 4 != 0:
                buf.append(0)
            p_off = len(buf)
            buf.extend(data_bytes)

            # IMAGE_RESOURCE_DATA_ENTRY: OffsetToData (RVA -> needs ADDR32NB reloc!), Size, CodePage, Reserved
            struct.pack_into('<IIII', buf, cur_data_entry, p_off, len(data_bytes), 0, 0)
            relocs.append(cur_data_entry)

            cur_lang_dir += 24
            cur_data_entry += 16

        cur_type_dir += 16 + 8 * len(items)

    while len(buf) % 4 != 0:
        buf.append(0)

    # Build COFF Object File (IMAGE_FILE_MACHINE_AMD64 = 0x8664)
    # 1 section (.rsrc), 1 symbol (.rsrc section symbol) so relocations target SymbolTableIndex = 0
    coff_hdr_size = 20
    sec_hdr_size = 40
    sec_data_off = coff_hdr_size + sec_hdr_size
    reloc_off = sec_data_off + len(buf)
    reloc_bytes = bytearray()
    for r_va in relocs:
        # IMAGE_REL_AMD64_ADDR32NB = 0x0003, SymbolTableIndex = 0 (.rsrc)
        reloc_bytes.extend(struct.pack('<IIH', r_va, 0, 3))

    sym_off = reloc_off + len(reloc_bytes)
    # Minimal 18-byte symbol for ".rsrc" (section 1, storage class 3 STATIC)
    sym_bytes = struct.pack('<8sIHHBB', b'.rsrc\x00\x00\x00', 0, 1, 0, 3, 0)
    # String table (empty, 4-byte length = 4)
    str_tbl = struct.pack('<I', 4)

    coff_hdr = struct.pack('<HHIIIHH', 0x8664, 1, 0, sym_off, 1, 0, 0)
    # IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ = 0x40000040
    sec_hdr = struct.pack('<8sIIIIIIHHI', b'.rsrc\x00\x00\x00', 0, 0, len(buf), sec_data_off,
                          reloc_off, 0, len(relocs), 0, 0x40000040)

    with open(out_path, 'wb') as f:
        f.write(coff_hdr)
        f.write(sec_hdr)
        f.write(buf)
        f.write(reloc_bytes)
        f.write(sym_bytes)
        f.write(str_tbl)
    print(f'Wrote {out_path} ({os.path.getsize(out_path)} bytes, {len(images)} icon sizes + manifest)')


if __name__ == '__main__':
    build_rsrc_syso(ICO_PATH, OUT_SYSO)
