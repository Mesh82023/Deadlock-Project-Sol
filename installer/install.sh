#!/usr/bin/env bash
# Project Sol 1.1 - Linux installer / uninstaller for Deadlock
# Linux port of files/project_sol.ps1 (the file started by Install.bat).
#
# What it changes (all inside Deadlock/game/citadel):
#   addons/maps/dl_midtown.vpk        the Project Sol maps get copied here
#   addons/maps/dl_hideout.vpk
#   gameinfo.gi                       only if it doesn't load the addons folder yet
#   gameinfo.gi.project_sol_backup    a copy of gameinfo.gi from before that edit
#   project_sol_install.json          a record of what was done, so uninstalling can undo it
#   project_sol_backup/               only if another mod already had a map in the same spot:
#                                     its file is moved here and put back when you uninstall
#
# Valve's own map files are only ever read, never changed.
#
# Usage:
#   ./install.sh                    install
#   ./install.sh --uninstall        uninstall
#   ./install.sh --preview          show the plan, change nothing
#   ./install.sh --yes              answer yes to every question
#   ./install.sh --deadlock PATH    path to the Deadlock folder
#
# MIT license. Ported from the Project Sol installer by Mesh82023
# https://github.com/Mesh82023/Deadlock-Project-Sol

set -u

VERSION="1.1"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FILES="$SCRIPT_DIR/files"

UNINSTALL=0
PREVIEW=0
YES=0
DEADLOCK_ARG=""

# Linux-only scratch state
WORK=""
CITADEL=""
ADDONS=""
GAMEINFO=""
RECORD_FILE=""
MAP_TARGET=()

# Colors (only when writing to a terminal)
if [ -t 1 ]; then
    C_CYAN=$'\e[36m'; C_GREEN=$'\e[32m'; C_YELLOW=$'\e[33m'
    C_RED=$'\e[31m'; C_GRAY=$'\e[90m'; C_OFF=$'\e[0m'
else
    C_CYAN=""; C_GREEN=""; C_YELLOW=""; C_RED=""; C_GRAY=""; C_OFF=""
fi

usage() {
    sed -n '2,27p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

say() {
    local text="$1" color="${2:-Gray}" code
    case "$color" in
        Cyan)   code="$C_CYAN" ;;
        Green)  code="$C_GREEN" ;;
        Yellow) code="$C_YELLOW" ;;
        Red)    code="$C_RED" ;;
        Gray)   code="$C_GRAY" ;;
        *)      code="" ;;
    esac
    if [ -n "$code" ]; then
        printf '%s%s%s\n' "$code" "$text" "$C_OFF"
    else
        printf '%s\n' "$text"
    fi
}

die() {
    say "$1" Red
    exit 1
}

ask() {
    if [ "$YES" -eq 1 ]; then return 0; fi
    local q="$1" ans
    read -r -p "$q [y/n] " ans || return 1
    [[ "$ans" =~ ^[[:space:]]*[yY] ]]
}

check_writable() {
    local p="$1"
    if [ ! -w "$p" ]; then
        die "$p is not writable. Run: chmod u+w \"$p\"  (and make sure Deadlock and Steam are closed), then try again. Nothing was changed."
    fi
}

# Deletes a folder, then its parent and so on, but only while they are empty.
remove_empty_folders() {
    local cur="${1%/}" stop="${2%/}"
    while [[ "$cur" == "$stop"/* ]]; do
        rmdir -- "$cur" 2>/dev/null || break
        cur="$(dirname -- "$cur")"
    done
}

# ---------------------------------------------------------------- finding Deadlock

test_deadlock_dir() {
    local d="$1"
    [ -n "$d" ] && [ -f "$d/game/citadel/gameinfo.gi" ]
}

# Sets DEADLOCK_DIR. Reads the Linux Steam folders and Steam's libraryfolders.vdf.
DEADLOCK_DIR=""
get_deadlock_dir() {
    if [ -n "$DEADLOCK_ARG" ]; then
        if test_deadlock_dir "$DEADLOCK_ARG"; then
            DEADLOCK_DIR="$(realpath -- "$DEADLOCK_ARG")"
            return 0
        fi
        die "There's no game/citadel/gameinfo.gi in $DEADLOCK_ARG, so that isn't a Deadlock folder."
    fi

    local -a libs=()
    local p steam list lib d
    for p in "$HOME/.steam/steam" "$HOME/.steam/root" "$HOME/.local/share/Steam" "/usr/local/share/Steam"; do
        [ -d "$p" ] && libs+=("$p")
    done

    local -a vdfs=()
    for p in "${libs[@]}"; do
        if [ -f "$p/steamapps/libraryfolders.vdf" ]; then
            vdfs+=("$p/steamapps/libraryfolders.vdf")
        fi
    done
    for list in "${vdfs[@]}"; do
        while IFS= read -r p; do
            [ -n "$p" ] && libs+=("$p")
        done < <(sed -n 's/^[[:space:]]*"path"[[:space:]]*"\(.*\)".*/\1/p' "$list" 2>/dev/null | sed 's#\\\\#/#g')
    done

    local -A seen=()
    for lib in "${libs[@]}"; do
        [ -n "$lib" ] || continue
        [ -n "${seen[$lib]:-}" ] && continue
        seen["$lib"]=1
        d="${lib%/}/steamapps/common/Deadlock"
        if test_deadlock_dir "$d"; then
            DEADLOCK_DIR="$(realpath -- "$d")"
            return 0
        fi
    done

    if [ "$YES" -eq 1 ]; then
        die "Couldn't find Deadlock. Add --deadlock with the path to it."
    fi
    say "Couldn't find Deadlock on its own." Yellow
    say 'In Steam, right-click Deadlock, then Manage, then Browse local files, and copy that folder'"'"'s path.'
    local readp
    read -r -p 'Paste the path here: ' readp || true
    readp="${readp#"${readp%%[![:space:]]*}"}"
    readp="${readp%"${readp##*[![:space:]]}"}"
    readp="${readp#\"}"
    readp="${readp%\"}"
    if test_deadlock_dir "$readp"; then
        DEADLOCK_DIR="$(realpath -- "$readp")"
        return 0
    fi
    die "There's no game/citadel/gameinfo.gi in there, so that isn't a Deadlock folder."
}

check_deadlock_not_running() {
    command -v pgrep >/dev/null 2>&1 || return 0
    local name
    for name in deadlock deadlock.exe project8 project8.exe; do
        if pgrep -x -i "$name" >/dev/null 2>&1; then
            die "Deadlock is running. Close it and try again."
        fi
    done
}

# ---------------------------------------------------------------- small helpers

md5_of_file() {
    md5sum -- "$1" | awk '{print toupper($1)}'
}

# MD5 of the first 1 MB plus the file size (same fingerprint as Get-MapSignature).
map_signature() {
    local path="$1" size hash
    size="$(stat -c '%s' -- "$path")" || return 1
    hash="$(head -c 1048576 -- "$path" | md5sum | awk '{print tolower($1)}')"
    printf '%s_%s\n' "$hash" "$size"
}

load_build_info() {
    python3 - "$1" <<'PY'
import json, sys
try:
    d = json.load(open(sys.argv[1], encoding='utf-8'))
    if not isinstance(d, dict):
        d = {}
except Exception:
    d = {}
def g(k):
    v = d.get(k)
    return '' if v is None else str(v)
sys.stdout.write('\x1f'.join([g('build_name'), g('md5'), g('size_bytes'), g('source_map_signature')]))
PY
}

# ---------------------------------------------------------------- gameinfo.gi
# The SearchPaths block regex and the two marker comments mirror project_sol.ps1 exactly.

gi() {
    python3 - "$@" <<'PY'
import re, sys

MARK_START = '// Project Sol - Start'
MARK_END = '// Project Sol - End'

def read(p):
    return open(p, encoding='latin-1', newline='').read()

def write(p, t):
    with open(p, 'w', encoding='latin-1', newline='') as f:
        f.write(t)

def find_block(text):
    return re.search(r'^[ \t]*SearchPaths\s*\{.*?\}', text, re.M | re.S)

def addons_on(text):
    m = find_block(text)
    if not m:
        sys.exit(2)
    block = m.group(0)
    okg = re.search(r'^[ \t]*Game[ \t]+"?citadel[/\\]addons"?[ \t]*(//.*)?\r?$', block, re.M)
    okm = re.search(r'^[ \t]*Mod[ \t]+"?citadel"?[ \t]*(//.*)?\r?$', block, re.M)
    print('1' if (okg and okm) else '0')

def add_paths(text):
    m = find_block(text)
    if not m:
        sys.exit(2)
    nl = '\r\n' if '\r\n' in text else '\n'
    original = m.group(0)
    indent = re.match(r'^[ \t]*', original).group(0)
    inside = original[original.index('{') + 1:]
    inside = inside[:inside.rindex('}')]
    inside = re.sub(
        r'^[ \t]*(Game|Mod|Write)[ \t]+"?(citadel|core|citadel[/\\]addons)"?[ \t]*(//.*)?\r?$\n?',
        '', inside, flags=re.M)
    paths = ''
    for p in ['Game citadel/addons', 'Mod citadel', 'Write citadel', 'Game citadel',
              'Mod core', 'Write core', 'Game core']:
        kind, where = p.split(' ')
        paths += indent + '\t' + kind.ljust(20) + where + nl
    block = (MARK_START + nl + indent + 'SearchPaths' + nl + indent + '{' +
             inside.rstrip() + nl + paths + indent + '}' + nl + MARK_END)
    return text[:m.start()] + block + text[m.end():]

def restore(text, original):
    i = text.find(MARK_START)
    j = text.find(MARK_END)
    if not original or i < 0 or j < i:
        return None
    return text[:i] + original + text[j + len(MARK_END):]

mode = sys.argv[1]
if mode == 'addons_on':
    addons_on(read(sys.argv[2]))
elif mode == 'block':
    m = find_block(read(sys.argv[2]))
    if not m:
        sys.exit(2)
    sys.stdout.write(m.group(0))
elif mode == 'add':
    write(sys.argv[3], add_paths(read(sys.argv[2])))
elif mode == 'restore':
    original = read(sys.argv[4])
    out = restore(read(sys.argv[2]), original)
    if out is None:
        sys.exit(3)
    write(sys.argv[3], out)
PY
}

gi_addons_on() {
    local out
    if out="$(gi addons_on "$1")"; then
        [ "$out" = "1" ]
    else
        die "gameinfo.gi has no SearchPaths block, so it can't be set up. Verify Deadlock in Steam and try again."
    fi
}

gi_block_to_file() {
    if ! gi block "$1" > "$2"; then
        die "gameinfo.gi has no SearchPaths block, so it can't be set up. Verify Deadlock in Steam and try again."
    fi
}

gi_add() {
    gi add "$1" "$2" || die "The edit to gameinfo.gi came out wrong, so nothing was changed."
}

gi_restore() {
    gi restore "$1" "$2" "$3"
}

# ---------------------------------------------------------------- install record

rec() {
    python3 - "$@" <<'PY'
import json, sys, datetime

mode = sys.argv[1]

def load(p):
    try:
        d = json.load(open(p, encoding='utf-8'))
        return d if isinstance(d, dict) else {}
    except Exception:
        return {}

if mode == 'our_md5s':
    d = load(sys.argv[2])
    out, seen = [], set()
    def add(v):
        if isinstance(v, str) and v and v.upper() not in seen:
            seen.add(v.upper())
            out.append(v)
    add(d.get('md5'))
    for v in d.get('our_md5s') or []:
        add(v)
    ms = d.get('maps') or {}
    if isinstance(ms, dict):
        for m in ms.values():
            if isinstance(m, dict):
                add(m.get('md5'))
    for v in out:
        print(v)
elif mode == 'replaced':
    d = load(sys.argv[2])
    rf = d.get('replaced_files') or {}
    if isinstance(rf, dict):
        for k, v in rf.items():
            if isinstance(v, str):
                print(f"{k}\t{v}")
elif mode == 'orig':
    d = load(sys.argv[2])
    v = d.get('orig_searchpaths')
    if isinstance(v, str):
        with open(sys.argv[3], 'w', encoding='latin-1', newline='') as f:
            f.write(v)
elif mode == 'valid':
    try:
        json.load(open(sys.argv[2], encoding='utf-8'))
        sys.exit(0)
    except Exception:
        sys.exit(1)
elif mode == 'write':
    rec_file, b1, b2, older1, older2, orig_file = sys.argv[2:8]
    extra = sys.argv[8:]
    builds = [load(b1), load(b2)]
    our, seen = [], set()
    def add(v):
        if isinstance(v, str) and v and v.upper() not in seen:
            seen.add(v.upper())
            our.append(v)
    for b in builds:
        add(b.get('md5'))
    add(older1)
    add(older2)
    old = load(rec_file)
    add(old.get('md5'))
    for v in old.get('our_md5s') or []:
        add(v)
    ms = old.get('maps') or {}
    if isinstance(ms, dict):
        for m in ms.values():
            if isinstance(m, dict):
                add(m.get('md5'))
    maps = {}
    for i, mid in enumerate(['dl_midtown', 'dl_hideout']):
        b = builds[i]
        maps[mid] = {
            'build_name': b.get('build_name'),
            'md5': b.get('md5'),
            'size_bytes': b.get('size_bytes'),
        }
    replaced = {}
    for e in extra:
        if '=' in e:
            k, v = e.split('=', 1)
            if k and v:
                replaced[k] = v
    orig = None
    if orig_file:
        try:
            t = open(orig_file, encoding='latin-1', newline='').read()
            if t:
                orig = t
        except Exception:
            pass
    rec = {
        'mod': 'Project Sol',
        'version': '1.1',
        'maps': maps,
        'our_md5s': our,
        'installed_files': ['addons/maps/dl_midtown.vpk', 'addons/maps/dl_hideout.vpk'],
        'replaced_files': replaced,
        'orig_searchpaths': orig,
        'installed': datetime.datetime.now().strftime('%Y-%m-%dT%H:%M:%S'),
    }
    with open(rec_file, 'w', encoding='utf-8') as f:
        json.dump(rec, f, indent=2, ensure_ascii=False)
PY
}

# ---------------------------------------------------------------- maps

MAP_IDS=(dl_midtown dl_hideout)
MAP_NAMES=(Midtown Hideout)
MAP_FILES=(dl_midtown.vpk addons/maps/dl_hideout.vpk)
MAP_INFOS=(build_info.json hideout_build_info.json)
OLDER_MAPS=(5554476A9AA86BC918E95131E9B3B043 48CE07161ED879804B890EFCBAE5DE55)

MAP_TARGET=()
MAP_SOURCE=()
MAP_BNAME=()
MAP_MD5=()
MAP_SIZE=()
MAP_SRC_SIG=()

# Every map MD5 Project Sol has ever put here, for Test-OurMap.
declare -A OUR_MD5_SET=()
build_our_md5_set() {
    local m
    for m in "${MAP_MD5[@]}"; do
        [ -n "$m" ] && OUR_MD5_SET["${m^^}"]=1
    done
    for m in "${OLDER_MAPS[@]}"; do
        [ -n "$m" ] && OUR_MD5_SET["${m^^}"]=1
    done
    if [ -f "$RECORD_FILE" ]; then
        while IFS= read -r m; do
            [ -n "$m" ] && OUR_MD5_SET["${m^^}"]=1
        done < <(rec our_md5s "$RECORD_FILE")
    fi
}

# True only if the file is exactly one of our maps.
test_our_map() {
    local md5
    md5="$(md5_of_file "$1")" || return 1
    [ -n "${OUR_MD5_SET[$md5]:-}" ]
}

# Everything in addons that isn't one of our two maps (replays and Mod Manager's
# note don't count as mods).
count_other_mods() {
    local n=0 p base
    [ -d "$ADDONS" ] || { printf '0\n'; return; }
    while IFS= read -r -d '' p; do
        case "$p" in
            "$ADDONS/maps/dl_midtown.vpk"|"$ADDONS/maps/dl_hideout.vpk") continue ;;
            *.dem|*.psol_tmp) continue ;;
        esac
        base="${p##*/}"
        [ "$base" = ".dmm.json" ] && continue
        n=$((n + 1))
    done < <(find "$ADDONS" -type f -print0 2>/dev/null)
    printf '%s\n' "$n"
}

# ---------------------------------------------------------------- cleanup

cleanup_all() {
    local i
    if [ "${#MAP_TARGET[@]}" -gt 0 ]; then
        for i in "${!MAP_TARGET[@]}"; do
            [ -n "${MAP_TARGET[$i]:-}" ] && rm -f -- "${MAP_TARGET[$i]}.psol_tmp" 2>/dev/null
        done
    fi
    if [ -n "${ADDONS:-}" ] && [ -n "${CITADEL:-}" ]; then
        remove_empty_folders "$ADDONS/maps" "$CITADEL"
    fi
    if [ -n "${WORK:-}" ]; then
        rm -rf -- "$WORK" 2>/dev/null
    fi
}

# ---------------------------------------------------------------- install

start_install() {
    local i source target stock size

    for i in "${!MAP_IDS[@]}"; do
        source="${MAP_SOURCE[i]}"
        if [ ! -f "$source" ] || [ -z "${MAP_MD5[i]:-}" ]; then
            die "${MAP_FILES[i]} or ${MAP_INFOS[i]} is missing from the files folder. Extract the whole zip again."
        fi
    done

    for i in "${!MAP_IDS[@]}"; do
        stock="$CITADEL/maps/${MAP_IDS[i]}.vpk"
        if [ ! -f "$stock" ]; then
            die "Valve's own ${MAP_IDS[i]}.vpk is missing. Verify Deadlock in Steam and try again."
        fi
        if [ "$(map_signature "$stock")" != "${MAP_SRC_SIG[i]:-}" ]; then
            say "Valve has changed ${MAP_NAMES[i]} since this version of Project Sol was made, so it might not match the game anymore." Yellow
            say 'Check the GitHub page for a newer version first.' Yellow
            if ! ask 'Install anyway?'; then
                say 'Stopped. Nothing was changed.'
                return
            fi
        fi
    done

    local -A backups=()
    local -A someone=()
    if [ -f "$RECORD_FILE" ]; then
        local rid rpath
        while IFS=$'\t' read -r rid rpath; do
            [ -n "$rid" ] || continue
            rpath="${rpath//\\//}"
            if [ -f "$CITADEL/$rpath" ]; then
                backups["$rid"]="$rpath"
            fi
        done < <(rec replaced "$RECORD_FILE")
    fi

    say 'Checking what is already in the addons folder...'
    local space=$((100 * 1024 * 1024))
    for i in "${!MAP_IDS[@]}"; do
        source="${MAP_SOURCE[i]}"
        space=$(( space + $(stat -c '%s' -- "$source") ))
        target="${MAP_TARGET[i]}"
        if [ -f "$target" ] && ! test_our_map "$target"; then
            someone[$i]=1
            local bname="project_sol_backup/${MAP_IDS[i]}.vpk" n=2
            while [ -f "$CITADEL/$bname" ]; do
                bname="project_sol_backup/${MAP_IDS[i]} ($n).vpk"
                n=$((n + 1))
            done
            backups["${MAP_IDS[i]}"]="$bname"
        fi
    done

    local free
    free="$(df -B1 --output=avail "$CITADEL" 2>/dev/null | awk 'NR==2{print $1}')"
    if [ -z "$free" ]; then
        free="$(df -Pk "$CITADEL" | awk 'NR==2{print $4*1024}')"
    fi
    if [ -n "$free" ] && [ "$free" -lt "$space" ]; then
        die "$(awk -v s="$space" 'BEGIN{printf "Not enough free space on the drive Deadlock is on. It needs about %.1f GB.", s/1073741824}')"
    fi

    local old_info="$WORK/old_gameinfo.txt"
    local new_info="$WORK/new_gameinfo.txt"
    local original_file="$WORK/orig_searchpaths.txt"
    cp -- "$GAMEINFO" "$old_info" || die "Couldn't read gameinfo.gi."
    local addons_were_on=0
    if gi_addons_on "$old_info"; then addons_were_on=1; fi
    if [ -f "$RECORD_FILE" ]; then rec orig "$RECORD_FILE" "$original_file" || true; fi
    cp -- "$old_info" "$new_info" || die "Couldn't prepare gameinfo.gi."
    if [ "$addons_were_on" -eq 0 ]; then
        check_writable "$GAMEINFO"
        gi_block_to_file "$old_info" "$original_file" || exit 1
        gi_add "$old_info" "$new_info" || exit 1
        if ! gi_addons_on "$new_info"; then
            die "The edit to gameinfo.gi came out wrong, so nothing was changed."
        fi
    fi

    # ---- say what is about to happen ----
    say ''
    say 'This will:' Cyan
    for i in "${!MAP_IDS[@]}"; do
        if [ -n "${someone[$i]:-}" ]; then
            say "  - move another mod's ${MAP_IDS[i]}.vpk to ${backups[${MAP_IDS[i]}]:-} (uninstalling puts it back)" Yellow
        fi
        size="$(stat -c '%s' -- "${MAP_SOURCE[i]}")"
        say "$(awk -v n="${MAP_NAMES[i]}" -v id="${MAP_IDS[i]}" -v s="$size" 'BEGIN{printf "  - copy the %s map to addons/maps/%s.vpk (%.1f GB)", n, id, s/1073741824}')"
    done
    if [ "$addons_were_on" -eq 1 ]; then
        say '  - leave gameinfo.gi alone, since it already loads the addons folder'
    else
        say '  - edit gameinfo.gi so the game loads the addons folder, and save a copy of it first'
    fi
    say '  - write project_sol_install.json, so uninstalling knows what to undo'

    if [ "$addons_were_on" -eq 0 ]; then
        local -a sleeping=()
        local p base
        while IFS= read -r -d '' p; do
            base="${p##*/}"
            if [[ "$base" =~ ^pak[0-9]+_dir\.vpk$ ]]; then
                sleeping+=("$base")
            fi
        done < <(find "$ADDONS" -maxdepth 1 -type f -print0 2>/dev/null)
        if [ "${#sleeping[@]}" -gt 0 ]; then
            say ''
            say "Heads up: you have ${#sleeping[@]} other mod(s) in the addons folder that are switched off right now:" Yellow
            for p in "${sleeping[@]}"; do say "  $p" Yellow; done
            say 'Project Sol needs the addons folder switched on, and that switches those on too. If one is out of date,' Yellow
            say 'Deadlock can crash when it starts with an error about a "layout file". Old HUD and menu mods do this.' Yellow
            say 'Update or remove the old ones if that happens.' Yellow
        fi
    fi

    say ''
    if [ "$PREVIEW" -eq 1 ]; then
        say 'This was only a preview. Nothing was changed.' Green
        return
    fi
    if ! ask 'Go ahead?'; then
        say 'Stopped. Nothing was changed.'
        return
    fi

    # ---- copy next to where the maps go, and check the copies before touching anything ----
    mkdir -p -- "$ADDONS/maps" || die "Couldn't create the addons/maps folder."
    for i in "${!MAP_IDS[@]}"; do
        say "Copying ${MAP_NAMES[i]}. This can take a minute..."
        source="${MAP_SOURCE[i]}"
        target="${MAP_TARGET[i]}"
        if ! cp -- "$source" "${target}.psol_tmp"; then
            die "Couldn't copy ${MAP_NAMES[i]}. Nothing was changed."
        fi
        if [ "$(md5_of_file "${target}.psol_tmp")" != "${MAP_MD5[i]^^}" ]; then
            die "The ${MAP_NAMES[i]} map is damaged (its MD5 doesn't match). Download Project Sol again. Nothing was changed."
        fi
    done

    # ---- write the record first, so even an interrupted install can be undone ----
    local -a backup_args=()
    local id
    for id in "${!backups[@]}"; do
        backup_args+=("$id=${backups[$id]}")
    done
    rec write "$RECORD_FILE" "$FILES/build_info.json" "$FILES/hideout_build_info.json" \
        "5554476A9AA86BC918E95131E9B3B043" "48CE07161ED879804B890EFCBAE5DE55" \
        "$original_file" "${backup_args[@]}" \
        || die "Couldn't write project_sol_install.json. Nothing was changed."

    # ---- swap the maps in ----
    for i in "${!MAP_IDS[@]}"; do
        target="${MAP_TARGET[i]}"
        if [ -n "${someone[$i]:-}" ]; then
            local to="$CITADEL/${backups[${MAP_IDS[i]}]:-}"
            mkdir -p -- "$(dirname -- "$to")" || die "Couldn't create the backup folder."
            mv -f -- "$target" "$to" || die "Couldn't move another mod's ${MAP_IDS[i]}.vpk."
            say "Moved another mod's ${MAP_IDS[i]}.vpk to ${backups[${MAP_IDS[i]}]:-}"
        fi
        mv -f -- "${target}.psol_tmp" "$target" || die "Couldn't install ${MAP_NAMES[i]}."
        say "Installed ${MAP_NAMES[i]}"
    done
    remove_empty_folders "$ADDONS/maps" "$CITADEL"

    if [ "$addons_were_on" -eq 0 ]; then
        cp -- "$old_info" "$GAMEINFO.project_sol_backup" || die "Couldn't save gameinfo.gi.project_sol_backup."
        cp -- "$new_info" "$GAMEINFO" || die "Couldn't write gameinfo.gi."
        say 'Edited gameinfo.gi (the old one is saved as gameinfo.gi.project_sol_backup)'
    fi

    say ''
    say 'Project Sol is installed. Start Deadlock and have fun!' Green
    say 'If a Deadlock update turns the map back to normal, run install.sh again.'
}

# ---------------------------------------------------------------- uninstall

start_uninstall() {
    say 'Checking what is installed...'
    local -a there=() ours=() backup=()
    local -A backrel=()
    local i t b rid rpath p base
    local old_info new_info original_file

    if [ -f "$RECORD_FILE" ]; then
        while IFS=$'\t' read -r rid rpath; do
            [ -n "$rid" ] || continue
            rpath="${rpath//\\//}"
            backrel["$rid"]="$rpath"
        done < <(rec replaced "$RECORD_FILE")
    fi

    for i in "${!MAP_IDS[@]}"; do
        t="${MAP_TARGET[i]}"
        if [ -f "$t" ]; then there[i]=1; else there[i]=0; fi
        if [ "${there[i]}" -eq 1 ] && test_our_map "$t"; then ours[i]=1; else ours[i]=0; fi
        backup[i]=""
        if [ -n "${backrel[${MAP_IDS[i]}]:-}" ]; then
            b="$CITADEL/${backrel[${MAP_IDS[i]}]}"
            if [ -f "$b" ]; then backup[i]="$b"; fi
        fi
    done

    old_info="$WORK/uninstall_gameinfo.txt"
    new_info="$WORK/new_gameinfo.txt"
    original_file="$WORK/orig_searchpaths.txt"
    cp -- "$GAMEINFO" "$old_info" || die "Couldn't read gameinfo.gi."
    if [ -f "$RECORD_FILE" ]; then rec orig "$RECORD_FILE" "$original_file" || true; fi
    if [ ! -s "$original_file" ] && [ -f "$GAMEINFO.project_sol_backup" ]; then
        local bak_info="$WORK/gameinfo_backup.txt"
        if cp -- "$GAMEINFO.project_sol_backup" "$bak_info" 2>/dev/null; then
            gi block "$bak_info" > "$original_file" 2>/dev/null || true
        fi
    fi
    cp -- "$old_info" "$new_info" || die "Couldn't prepare gameinfo.gi."
    local have_new=0
    if [ -s "$original_file" ] && gi_restore "$old_info" "$new_info" "$original_file"; then
        have_new=1
    else
        cp -- "$old_info" "$new_info" 2>/dev/null || true
    fi

    # Other mods still need the addons folder switched on, and that includes any
    # map we're leaving or putting back.
    local others_left=0
    if [ "$(count_other_mods)" -gt 0 ]; then others_left=1; fi
    for i in "${!MAP_IDS[@]}"; do
        if [ -n "${backup[i]:-}" ] || { [ "${there[i]}" -eq 1 ] && [ "${ours[i]}" -eq 0 ]; }; then
            others_left=1
        fi
    done
    if [ "$have_new" -eq 1 ] && [ "$others_left" -eq 0 ]; then
        check_writable "$GAMEINFO"
    fi

    # Leftover from the old 1.0 Windows installer (under Proton's LOCALAPPDATA).
    local -a old_folders=()
    if [ -n "${LOCALAPPDATA:-}" ] && [ -d "$LOCALAPPDATA/ProjectSolInstaller" ]; then
        old_folders+=("$LOCALAPPDATA/ProjectSolInstaller")
    fi
    local userdir
    for userdir in "$HOME/.steam/steam/steamapps/compatdata/1422450/pfx/drive_c/users" \
                   "$HOME/.local/share/Steam/steamapps/compatdata/1422450/pfx/drive_c/users"; do
        if [ -d "$userdir" ]; then
            for p in "$userdir"/*/AppData/Local/ProjectSolInstaller; do
                [ -d "$p" ] && old_folders+=("$p")
            done
        fi
    done

    # ---- say what is about to happen ----
    local -a plan=()
    for i in "${!MAP_IDS[@]}"; do
        if [ "${ours[i]}" -eq 1 ]; then
            plan+=("delete addons/maps/${MAP_IDS[i]}.vpk")
        fi
        if [ -n "${backup[i]:-}" ] && { [ "${ours[i]}" -eq 1 ] || [ "${there[i]}" -eq 0 ]; }; then
            plan+=("put the ${MAP_IDS[i]}.vpk from your other mod back")
        fi
    done
    if [ "$have_new" -eq 1 ] && [ "$others_left" -eq 0 ]; then
        plan+=('put the original lines back in gameinfo.gi')
    fi
    if [ -f "$RECORD_FILE" ] && rec valid "$RECORD_FILE" 2>/dev/null; then
        plan+=('delete project_sol_install.json')
    fi
    for p in "${old_folders[@]}"; do
        plan+=("delete $p (left by the 1.0 installer)")
    done

    for i in "${!MAP_IDS[@]}"; do
        if [ "${there[i]}" -eq 1 ] && [ "${ours[i]}" -eq 0 ]; then
            say "addons/maps/${MAP_IDS[i]}.vpk isn't a Project Sol map, so it will be left alone." Yellow
            if [ -n "${backup[i]:-}" ]; then
                say "An older file from another mod is still saved in ${backup[i]}" Yellow
            fi
        fi
    done
    if [ "$have_new" -eq 1 ] && [ "$others_left" -eq 1 ]; then
        say 'You have other mods in the addons folder, so gameinfo.gi stays as it is to keep them working.'
    fi
    if [ "${#plan[@]}" -eq 0 ]; then
        say 'Project Sol is not installed. There is nothing to remove.' Green
        return
    fi
    say ''
    say 'This will:' Cyan
    for p in "${plan[@]}"; do say "  - $p"; done
    say ''
    if [ "$PREVIEW" -eq 1 ]; then
        say 'This was only a preview. Nothing was changed.' Green
        return
    fi
    if ! ask 'Go ahead?'; then
        say 'Stopped. Nothing was changed.'
        return
    fi

    # ---- do it ----
    for i in "${!MAP_IDS[@]}"; do
        if [ "${ours[i]}" -eq 1 ]; then
            rm -f -- "${MAP_TARGET[i]}" || die "Couldn't delete ${MAP_TARGET[i]}."
            say "Deleted ${MAP_NAMES[i]}"
        fi
        if [ -n "${backup[i]:-}" ] && { [ "${ours[i]}" -eq 1 ] || [ "${there[i]}" -eq 0 ]; }; then
            mkdir -p -- "$(dirname -- "${MAP_TARGET[i]}")" || die "Couldn't create the addons/maps folder."
            mv -f -- "${backup[i]}" "${MAP_TARGET[i]}" || die "Couldn't put the ${MAP_IDS[i]}.vpk from your other mod back."
            say "Put the ${MAP_IDS[i]}.vpk from your other mod back"
        fi
    done
    if [ "$have_new" -eq 1 ] && [ "$others_left" -eq 0 ]; then
        cp -- "$new_info" "$GAMEINFO" || die "Couldn't write gameinfo.gi."
        if [ -f "$GAMEINFO.project_sol_backup" ]; then
            rm -f -- "$GAMEINFO.project_sol_backup" || die "Couldn't remove gameinfo.gi.project_sol_backup."
        fi
        say 'Put the original lines back in gameinfo.gi'
    fi
    if [ -f "$RECORD_FILE" ]; then
        rm -f -- "$RECORD_FILE" || die "Couldn't delete project_sol_install.json."
    fi
    for p in "${old_folders[@]}"; do
        rm -rf -- "$p" 2>/dev/null || true
    done
    remove_empty_folders "$ADDONS/maps" "$CITADEL"
    remove_empty_folders "$CITADEL/project_sol_backup" "$CITADEL"
    say ''
    say 'Project Sol is uninstalled.' Green
}

# ---------------------------------------------------------------- start

while [ $# -gt 0 ]; do
    case "$1" in
        --uninstall|-Uninstall) UNINSTALL=1 ;;
        --preview|-Preview)     PREVIEW=1 ;;
        --yes|-Yes|-y)          YES=1 ;;
        --deadlock|-Deadlock)
            [ $# -ge 2 ] || { echo "Missing value for $1" >&2; exit 2; }
            DEADLOCK_ARG="$2"; shift ;;
        --deadlock=*)           DEADLOCK_ARG="${1#*=}" ;;
        --help|-h)              usage; exit 0 ;;
        *) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;;
    esac
    shift
done

if [ ! -d "$FILES" ]; then
    die "The files folder is missing. Right-click the zip, choose Extract All, and run install.sh from the new folder."
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/project_sol.XXXXXX")" || die "Couldn't create a temporary folder."
trap cleanup_all EXIT

say ''
say "Project Sol $VERSION" Cyan
check_deadlock_not_running

get_deadlock_dir || exit 1
say "Found Deadlock: $DEADLOCK_DIR"

GAME="$DEADLOCK_DIR"
CITADEL="$GAME/game/citadel"
ADDONS="$CITADEL/addons"
GAMEINFO="$CITADEL/gameinfo.gi"
RECORD_FILE="$CITADEL/project_sol_install.json"

for i in "${!MAP_IDS[@]}"; do
    MAP_TARGET[i]="$ADDONS/maps/${MAP_IDS[i]}.vpk"
    MAP_SOURCE[i]="$FILES/${MAP_FILES[i]}"
    IFS=$'\x1f' read -r MAP_BNAME[i] MAP_MD5[i] MAP_SIZE[i] MAP_SRC_SIG[i] \
        < <(load_build_info "$FILES/${MAP_INFOS[i]}")
done
build_our_md5_set

if [ "$UNINSTALL" -eq 1 ]; then
    start_uninstall
else
    start_install
fi
exit 0
