(() => {
  const $ = (id) => document.getElementById(id);
  const OPTS_KEY = 'psol_installer_opts_v1';
  const DEFAULT_OPTS = {
    auto_configure: true,
    verify_md5: true,
    preserve_mods: true,
    allow_mismatch: false,
  };

  function loadOpts() {
    try {
      const raw = localStorage.getItem(OPTS_KEY);
      if (!raw) return { ...DEFAULT_OPTS };
      const parsed = JSON.parse(raw);
      return {
        auto_configure: parsed.auto_configure !== false,
        verify_md5: parsed.verify_md5 !== false,
        preserve_mods: parsed.preserve_mods !== false,
        allow_mismatch: !!parsed.allow_mismatch,
      };
    } catch (_) {
      return { ...DEFAULT_OPTS };
    }
  }

  function saveOpts(o) {
    try {
      localStorage.setItem(OPTS_KEY, JSON.stringify(o));
    } catch (_) {}
  }

  const S = {
    status: null,
    job: null,
    busyAction: false,
    fontsLoadedFor: '',
    pollTimer: null,
    expanded: false,
    activeTab: 'settings', // 'settings' | 'diagnostics'
    opts: loadOpts(),
    preview: new URLSearchParams(location.search).get('preview') || '',
  };

  // Initialize preview mode layout immediately so first paint matches
  if (S.preview === 'advanced') {
    S.expanded = true;
    S.activeTab = 'settings';
  } else if (S.preview === 'diagnostics') {
    S.expanded = true;
    S.activeTab = 'diagnostics';
  }

  const ICONS = {
    sun: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="4.5"/><path d="M12 2.5v2.2M12 19.3v2.2M4.9 4.9l1.6 1.6M17.5 17.5l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.9 19.1l1.6-1.6M17.5 6.5l1.6-1.6"/></svg>`,
    check: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 12.5l4.2 4.2L18.5 7.5"/></svg>`,
    update: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 18V6M7 11l5-5 5 5"/></svg>`,
    warn: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4L3.5 19h17L12 4z"/><path d="M12 10v4.2M12 16.8h.01"/></svg>`,
  };

  async function api(url, method = 'GET', body = null) {
    const opt = { method, headers: {} };
    if (body !== null) {
      opt.headers['Content-Type'] = 'application/json';
      opt.body = JSON.stringify(body);
    }
    const r = await fetch(url, opt);
    const data = await r.json().catch(() => ({}));
    if (!r.ok && !data.cancelled) {
      throw new Error(data.error || ('HTTP ' + r.status));
    }
    return data;
  }

  function showToast(msg) {
    const t = $('toast');
    t.textContent = msg;
    t.classList.remove('hidden');
    clearTimeout(t._tm);
    t._tm = setTimeout(() => t.classList.add('hidden'), 2600);
  }

  function reloadFontsIfNeeded(st) {
    if (!st || !st.fonts_available || !st.deadlock_dir) return;
    if (S.fontsLoadedFor === st.deadlock_dir) return;
    S.fontsLoadedFor = st.deadlock_dir;
    if (document.fonts) {
      const tag = document.createElement('style');
      const v = Date.now();
      tag.textContent = `
        @font-face { font-family:'Reaver'; src:url('/fonts/reaver-regular.otf?v=${v}') format('opentype'); font-weight:400; }
        @font-face { font-family:'Reaver'; src:url('/fonts/reaver-semibold.otf?v=${v}') format('opentype'); font-weight:600; }
        @font-face { font-family:'Reaver'; src:url('/fonts/reaver-bold.otf?v=${v}') format('opentype'); font-weight:700; }
        @font-face { font-family:'Radiance'; src:url('/fonts/radiance-regular.otf?v=${v}') format('opentype'); font-weight:400; }
        @font-face { font-family:'Radiance'; src:url('/fonts/radiance-semibold.otf?v=${v}') format('opentype'); font-weight:600; }
        @font-face { font-family:'Radiance'; src:url('/fonts/radiance-bold.otf?v=${v}') format('opentype'); font-weight:700; }
        @font-face { font-family:'RadianceM'; src:url('/fonts/radiancem-regular.otf?v=${v}') format('opentype'); font-weight:400; }
      `;
      document.head.appendChild(tag);
    }
  }

  function fmtSize(bytes) {
    if (!bytes) return '—';
    if (bytes >= 1 << 30) return (bytes / (1 << 30)).toFixed(2) + ' GB';
    return (bytes / (1 << 20)).toFixed(1) + ' MB';
  }

  function shortBuildName(name) {
    if (!name) return 'Latest Build';
    // Compact long bake identifiers like "Winter CINE 8192S 6144L 2048P v6" -> "Winter CINE v6"
    const cleaned = name
      .replace(/\b\d+S\b/gi, '')
      .replace(/\b\d+L\b/gi, '')
      .replace(/\b\d+P\b/gi, '')
      .replace(/\s{2,}/g, ' ')
      .trim();
    if (cleaned.length <= 20) return cleaned || name;
    return cleaned.slice(0, 18) + '…';
  }

  // Maps shipped in this installer folder (Midtown always; Hideout when published)
  function pkgMaps(st) {
    return ((st && st.maps) || []).filter((m) => m.packaged);
  }

  function joinLabels(list) {
    if (list.length <= 1) return list.join('');
    return list.slice(0, -1).join(', ') + ' and ' + list[list.length - 1];
  }

  function mismatchMaps(st) {
    return pkgMaps(st).filter((m) => m.stock_mismatch);
  }

  function isDefaultOpts() {
    return (
      S.opts.auto_configure === DEFAULT_OPTS.auto_configure &&
      S.opts.verify_md5 === DEFAULT_OPTS.verify_md5 &&
      S.opts.preserve_mods === DEFAULT_OPTS.preserve_mods &&
      S.opts.allow_mismatch === DEFAULT_OPTS.allow_mismatch
    );
  }

  function syncSettingsUI() {
    $('optAutoConfigure').checked = S.opts.auto_configure;
    $('optVerifyMD5').checked = S.opts.verify_md5;
    $('optPreserveMods').checked = S.opts.preserve_mods;
    $('optAllowMismatch').checked = S.opts.allow_mismatch;

    const custom = !isDefaultOpts();
    $('settingsBadge').classList.toggle('custom', custom);
    $('settingsLabel').textContent = custom ? 'Custom settings' : 'Recommended settings';
    $('btnResetDefaults').classList.toggle('hidden', !custom);
  }

  function syncDrawerUI() {
    document.body.classList.toggle('is-expanded', S.expanded);
    $('advancedPanel').classList.toggle('hidden', !S.expanded);
    $('btnAdvanced').classList.toggle('open', S.expanded);
    $('btnAdvanced').setAttribute('aria-expanded', S.expanded ? 'true' : 'false');
    $('advChev').textContent = S.expanded ? '▴' : '▾';

    const onSettings = S.activeTab === 'settings';
    $('tabSettings').classList.toggle('active', onSettings);
    $('tabSettings').setAttribute('aria-selected', onSettings ? 'true' : 'false');
    $('tabDiagnostics').classList.toggle('active', !onSettings);
    $('tabDiagnostics').setAttribute('aria-selected', !onSettings ? 'true' : 'false');
    $('paneSettings').classList.toggle('hidden', !onSettings);
    $('paneDiagnostics').classList.toggle('hidden', onSettings);
  }

  async function setExpanded(exp, tab) {
    S.expanded = !!exp;
    if (tab) S.activeTab = tab;
    syncDrawerUI();
    if (!S.preview) {
      try {
        await api('/api/resize', 'POST', { expanded: S.expanded });
      } catch (_) {}
    }
  }

  function openModal({ tag, title, body, actions }) {
    $('modalTag').textContent = tag || 'NOTICE';
    $('modalTitle').textContent = title || '';
    $('modalBody').textContent = body || '';
    const actEl = $('modalActions');
    actEl.innerHTML = '';
    actions.forEach((a) => {
      const b = document.createElement('button');
      b.className = 'btn ' + (a.cls || 'ghost');
      b.textContent = a.label;
      b.onclick = () => {
        closeModal();
        if (a.onClick) a.onClick();
      };
      actEl.appendChild(b);
    });
    $('modalBackdrop').classList.remove('hidden');
  }

  function closeModal() {
    $('modalBackdrop').classList.add('hidden');
  }

  function setCrest(mode, iconKey, pctText) {
    const crest = $('statusCrest');
    crest.className = 'status-crest ' + (mode || 'ready');
    const ic = $('crestIcon');
    const pc = $('crestPct');
    if (pctText != null) {
      ic.classList.add('hidden');
      pc.classList.remove('hidden');
      pc.textContent = pctText;
    } else {
      pc.classList.add('hidden');
      ic.classList.remove('hidden');
      ic.innerHTML = ICONS[iconKey || 'sun'] || ICONS.sun;
    }
  }

  function setPill(id, txtId, stateCls, text) {
    const el = $(id);
    el.className = 'ready-pill' + (stateCls ? ' ' + stateCls : '');
    $(txtId).textContent = text;
  }

  function applyPreviewState(st, job) {
    if (!S.preview) return { st, job };
    const stP = JSON.parse(JSON.stringify(st));
    const jobP = JSON.parse(JSON.stringify(job));
    if (S.preview === 'ready') {
      stP.install_state = 'not_installed';
      stP.stock_map_ok = true;
      stP.stock_map_mismatch = false;
    } else if (S.preview === 'installing') {
      jobP.active = true;
      jobP.kind = 'install';
      jobP.pct = 64.0;
      jobP.speed_mbps = 412.5;
      jobP.bytes_done = Math.round((stP.payload_size_bytes || 1274614848) * 0.78);
      jobP.bytes_total = stP.payload_size_bytes || 1274614848;
      jobP.phase_text = 'Deploying dl_midtown.vpk…';
    } else if (S.preview === 'installed') {
      stP.install_state = 'up_to_date';
      stP.deps_ready = true;
      stP.installed_md5 = (stP.build_info && stP.build_info.md5) || 'A3CC39F8F0829EFF672105294AA966AB';
      jobP.kind = 'install';
      jobP.done_ok = true;
      jobP.pct = 100;
      jobP.phase_text = 'Project Sol installed and verified!';
    } else if (S.preview === 'advanced') {
      stP.install_state = 'not_installed';
    } else if (S.preview === 'diagnostics') {
      stP.install_state = 'up_to_date';
      stP.deps_ready = true;
      jobP.logs = [
        '[14:55:02] Target Deadlock folder: ' + (stP.deadlock_dir || 'C:\\Program Files (x86)\\Steam\\steamapps\\common\\Deadlock'),
        '[14:55:02] Stock maps\\dl_midtown.vpk signature verified: f3ef073d4acb…_1227839109',
        '[14:55:02] Configured gameinfo.gi SearchPaths (citadel/addons + Mod/Write citadel)',
        '[14:55:05] Copied dl_midtown.vpk (1.19 GB, src MD5 A3CC39F8F0829EFF672105294AA966AB)',
        '[14:55:07] Verified destination MD5: A3CC39F8F0829EFF672105294AA966AB',
      ];
    } else if (S.preview === 'warning') {
      stP.stock_map_ok = false;
      stP.stock_map_mismatch = true;
      stP.can_install = false;
      stP.can_install_force = true;
      const sm = (stP.checks || []).find((c) => c.id === 'stock_map');
      if (sm) {
        sm.status = 'warn';
        sm.summary = 'Signature Mismatch';
        sm.detail = 'Expected f3ef073d4acb…, found 9c12ab44019e….';
        sm.action_id = 'steam_verify';
        sm.action_label = 'Verify in Steam';
      }
    }
    return { st: stP, job: jobP };
  }

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function render(rawSt, rawJob) {
    const { st, job } = applyPreviewState(rawSt, rawJob);
    S.status = st;
    S.job = job;
    reloadFontsIfNeeded(st);
    syncSettingsUI();
    syncDrawerUI();

    const bi = st.build_info || {};
    const sizeTxt = fmtSize(st.payload_size_bytes || bi.size_bytes);
    const shortName = shortBuildName(bi.build_name);
    const maps = pkgMaps(st);
    const extraMaps = maps.filter((m) => !m.required);
    const mapNames = joinLabels(maps.map((m) => m.label)) || 'Midtown';
    const bp = $('buildPill');
    // With extra maps the pill names the maps (build names are in the tooltip & Diagnostics) so it fits 520 px
    bp.textContent = `${extraMaps.length ? maps.map((m) => m.label).join(' + ') : shortName} · ${sizeTxt}`;
    bp.title = maps.length
      ? maps.map((m) => {
          const mb = m.build_info || {};
          return `${m.label}: ${mb.build_name || 'Project Sol'} (${fmtSize(m.size_bytes)})${mb.md5 ? '\nMD5: ' + mb.md5 : ''}`;
        }).join('\n')
      : `${bi.build_name || 'Project Sol'} (${sizeTxt})${bi.md5 ? '\nMD5: ' + bi.md5 : ''}`;

    $('targetPath').textContent = st.deadlock_dir || 'Not detected — click Browse…';
    $('diagBuildName').textContent = (bi.build_name || '—') +
      extraMaps.map((m) => ` · ${m.label}: ${(m.build_info && m.build_info.build_name) || '?'}`).join('');
    const md5Full = bi.md5 || '—';
    $('valMD5').textContent = md5Full.length > 10 ? md5Full.slice(0, 10) + '…' : md5Full;
    $('chipMD5').dataset.full = bi.md5 || '';
    const sig = st.stock_map_sig || '—';
    $('diagStockSig').textContent = sig.length > 12 ? sig.slice(0, 12) + '…' : sig;

    // Alert Banner (only shown for real issues)
    const ab = $('alertBanner');
    const actWrap = $('alertActions');
    actWrap.innerHTML = '';
    ab.classList.remove('bad', 'hidden');
    if (st.zip_temp_warning) {
      ab.classList.add('bad');
      $('alertTag').textContent = 'EXTRACT ZIP';
      $('alertMsg').textContent = 'Extract this folder out of the .zip archive before installing.';
    } else if (st.deadlock_running) {
      ab.classList.add('bad');
      $('alertTag').textContent = 'GAME OPEN';
      $('alertMsg').textContent = 'Close Deadlock before installing or uninstalling.';
      const kb = document.createElement('button');
      kb.className = 'btn sm danger';
      kb.textContent = 'Close Game';
      kb.onclick = doKillDeadlock;
      actWrap.appendChild(kb);
    } else if (!st.payload_ok) {
      ab.classList.add('bad');
      $('alertTag').textContent = 'MISSING FILES';
      $('alertMsg').textContent = 'files\\dl_midtown.vpk is missing next to the installer.';
    } else if (st.stock_map_mismatch) {
      const mm = mismatchMaps(st).map((m) => m.id + '.vpk');
      $('alertTag').textContent = 'MAP MISMATCH';
      $('alertMsg').textContent = `Stock ${joinLabels(mm.length ? mm : ['dl_midtown.vpk'])} ${mm.length > 1 ? 'differ' : 'differs'} from Valve's baseline.`;
      const vb = document.createElement('button');
      vb.className = 'btn sm brass-outline';
      vb.textContent = 'Verify Steam';
      vb.onclick = () => runCheckAction('steam_verify');
      actWrap.appendChild(vb);
    } else {
      ab.classList.add('hidden');
    }

    // Quiet 3-Dot Readiness Row
    if (st.deadlock_dir) {
      setPill('pillGame', 'txtGame', '', 'Deadlock found');
    } else {
      setPill('pillGame', 'txtGame', 'bad', 'Deadlock not found');
    }

    if (!st.deadlock_dir) {
      setPill('pillStock', 'txtStock', 'dim', 'Map unchecked');
    } else if (st.stock_map_ok) {
      setPill('pillStock', 'txtStock', '', maps.length > 1 ? 'Stock maps clean' : 'Stock map clean');
    } else if (st.stock_map_mismatch) {
      setPill('pillStock', 'txtStock', 'warn', 'Map mismatch');
    } else {
      setPill('pillStock', 'txtStock', 'bad', 'Stock map missing');
    }

    const otherCount = (st.other_mods || []).length;
    if (!S.opts.preserve_mods && otherCount > 0) {
      setPill('pillMods', 'txtMods', 'warn', `${otherCount} mod${otherCount === 1 ? '' : 's'} will clear`);
    } else if (otherCount > 0) {
      setPill('pillMods', 'txtMods', '', `${otherCount} mod${otherCount === 1 ? '' : 's'} kept`);
    } else if (st.deps_ready) {
      setPill('pillMods', 'txtMods', '', 'Loader ready');
    } else if (S.opts.auto_configure) {
      setPill('pillMods', 'txtMods', '', 'Auto-setup ready');
    } else {
      setPill('pillMods', 'txtMods', 'warn', 'Manual loader');
    }

    // Hero Crest, Headline, Progress Rail & Buttons
    const progWrap = $('progressWrap');
    const progFill = $('progressFill');
    if (S.preview) progFill.classList.add('no-anim');
    else progFill.classList.remove('no-anim');

    const btnP = $('btnPrimary');
    const btnReinstall = $('btnReinstall');
    const btnLocate = $('btnLocate');
    const btnUninstall = $('btnUninstall');
    btnReinstall.classList.add('hidden');
    btnLocate.classList.add('hidden');
    btnUninstall.classList.add('hidden');

    // Finish screen: shown after an install in this session, until another job runs or the installer is reopened
    const thanks = !job.active && !job.error && !!job.done_ok && job.kind === 'install' && st.install_state === 'up_to_date';
    $('heroPanel').classList.toggle('is-thanks', thanks);

    const disabled = job.active || S.busyAction;

    if (job.active) {
      const pct = Math.max(0, Math.min(100, job.pct || 0));
      setCrest('ready', null, Math.round(pct) + '%');
      $('heroTitle').textContent =
        job.kind === 'uninstall' ? 'Uninstalling…'
        : job.kind === 'verify' ? 'Verifying…'
        : job.kind === 'deps' ? 'Configuring Loader…'
        : 'Installing Project Sol…';
      $('heroDesc').textContent =
        job.kind === 'uninstall' ? 'Removing Project Sol and restoring your Deadlock setup.'
        : job.kind === 'verify' ? 'Checking installed files against the package checksum.'
        : 'Copying files and verifying integrity automatically.';

      progWrap.classList.remove('hidden');
      progFill.className = 'progress-fill' + (S.preview ? ' no-anim' : '');
      progFill.style.width = pct.toFixed(1) + '%';
      $('phaseText').textContent = job.phase_text || 'Working…';
      $('speedText').textContent = job.speed_mbps > 0 ? `${job.speed_mbps.toFixed(0)} MB/s` : '';

      btnP.className = 'btn primary full lg';
      btnP.textContent = 'Working…';
      btnP.disabled = true;
    } else if (job.error) {
      setCrest('bad', 'warn', null);
      $('heroTitle').textContent = 'Something Went Wrong';
      $('heroDesc').textContent = job.error;

      progWrap.classList.remove('hidden');
      progFill.className = 'progress-fill bad' + (S.preview ? ' no-anim' : '');
      progFill.style.width = Math.max(4, job.pct || 0).toFixed(1) + '%';
      $('phaseText').textContent = 'Check Diagnostics or retry when ready.';
      $('speedText').textContent = '';

      btnP.className = 'btn primary full lg';
      btnP.textContent = '↻ Retry Install';
      btnP.disabled = disabled || !st.can_install_force;
      btnP.onclick = () => doInstall(false);
    } else if (!st.deadlock_dir) {
      progWrap.classList.add('hidden');
      setCrest('bad', 'warn', null);
      $('heroTitle').textContent = 'Deadlock Not Found';
      $('heroDesc').textContent = 'Select your Steam Deadlock folder to install Project Sol.';
      btnP.className = 'btn primary full lg';
      btnP.textContent = 'Locate Deadlock Folder…';
      btnP.disabled = disabled;
      btnP.onclick = doBrowse;
    } else if (st.install_state === 'up_to_date') {
      progWrap.classList.add('hidden');
      setCrest('installed', 'check', null);
      $('heroTitle').textContent = thanks ? 'Thank You' : 'Project Sol Active';
      $('heroDesc').textContent = thanks
        ? `${mapNames} ${maps.length > 1 ? 'are' : 'is'} ready. Enjoy the daylight.`
        : extraMaps.length
        ? `${mapNames} are installed, verified, and ready to play.`
        : `${shortName} is installed, verified, and ready to play.`;
      btnP.className = 'btn jade-primary full lg';
      btnP.textContent = '▶ Launch Deadlock';
      btnP.disabled = disabled;
      btnP.onclick = () => api('/api/open', 'POST', { kind: 'steam_launch' }).catch((e) => showToast(e.message));

      btnReinstall.classList.remove('hidden');
      btnUninstall.classList.remove('hidden');
    } else if (st.install_state === 'update_available') {
      progWrap.classList.add('hidden');
      setCrest('ready', 'update', null);
      $('heroTitle').textContent = 'Update Available';
      const pending = maps.filter((m) => m.state !== 'up_to_date').map((m) => m.label);
      $('heroDesc').textContent = extraMaps.length && pending.length
        ? `Ready to install the new ${joinLabels(pending)} build${pending.length > 1 ? 's' : ''} (${sizeTxt} total).`
        : `Ready to update to ${shortName} (${sizeTxt}).`;
      btnP.className = 'btn primary full lg';
      btnP.textContent = '↑ Update Project Sol';
      btnP.disabled = disabled || !st.can_install_force;
      btnP.onclick = () => doInstall(false);

      btnUninstall.classList.remove('hidden');
    } else if (!st.can_install_force) {
      progWrap.classList.add('hidden');
      setCrest('bad', 'warn', null);
      $('heroTitle').textContent = st.deadlock_running ? 'Close Deadlock First' : 'Action Needed';
      $('heroDesc').textContent = st.deadlock_running
        ? 'Close the game so Project Sol can safely update your files.'
        : 'Resolve the warning above before installing.';
      btnP.className = 'btn primary full lg';
      btnP.textContent = st.deadlock_running ? 'Close Deadlock & Continue' : '↓ Install Project Sol';
      btnP.disabled = st.deadlock_running ? disabled : true;
      btnP.onclick = st.deadlock_running ? doKillDeadlock : () => doInstall(false);
      btnLocate.classList.remove('hidden');
    } else if (st.stock_map_mismatch && !S.opts.allow_mismatch) {
      progWrap.classList.add('hidden');
      setCrest('warn', 'warn', null);
      $('heroTitle').textContent = 'Stock Map Changed';
      $('heroDesc').textContent = `Valve may have updated ${joinLabels(mismatchMaps(st).map((m) => m.label)) || 'Midtown'}. Verify in Steam or install anyway.`;
      btnP.className = 'btn primary full lg';
      btnP.textContent = '↓ Install Project Sol';
      btnP.disabled = disabled;
      btnP.onclick = () => doInstall(false);
      btnLocate.classList.remove('hidden');
    } else {
      progWrap.classList.add('hidden');
      setCrest('ready', 'sun', null);
      $('heroTitle').textContent = 'Ready to Install';
      $('heroDesc').textContent = extraMaps.length
        ? `Automatically configures your addon loader, installs ${mapNames} maps, and verifies integrity.`
        : 'Automatically configures your addon loader, installs Midtown, and verifies integrity.';
      btnP.className = 'btn primary full lg';
      btnP.textContent = '↓ Install Project Sol';
      btnP.disabled = disabled;
      btnP.onclick = () => doInstall(false);

      if (st.deps_ready) {
        btnUninstall.classList.remove('hidden');
      }
    }

    const anySecondary =
      !btnReinstall.classList.contains('hidden') ||
      !btnLocate.classList.contains('hidden') ||
      !btnUninstall.classList.contains('hidden');
    $('secondaryRow').classList.toggle('hidden', !anySecondary);

    btnReinstall.disabled = disabled || !st.can_install_force;
    btnLocate.disabled = disabled;
    btnUninstall.disabled = disabled || !st.deadlock_dir || st.deadlock_running;

    $('btnBrowse').disabled = disabled;
    $('btnOpenFolder').disabled = !st.deadlock_dir;
    $('btnOpenAddons').disabled = !st.deadlock_dir;
    $('btnVerify').disabled = disabled || !st.deadlock_dir;
    $('btnSetupDeps').disabled = disabled || !st.deadlock_dir || st.deadlock_running;
    $('btnSetupDeps').textContent = st.deps_ready ? '✓ Loader Ready' : 'Loader Only';
    $('btnRefresh').disabled = job.active;
    ['optAutoConfigure', 'optVerifyMD5', 'optPreserveMods', 'optAllowMismatch', 'btnResetDefaults'].forEach((id) => {
      $(id).disabled = disabled;
    });

    // Diagnostics Tab Checks & Log
    const checks = st.checks || [];
    const okCount = checks.filter((c) => c.status === 'ok').length;
    const db = $('diagBadge');
    db.textContent = `${okCount}/${checks.length}`;
    db.className = okCount === checks.length ? 'tab-badge' : 'tab-badge warn';

    const cl = $('checksList');
    cl.innerHTML = '';
    checks.forEach((c) => {
      const row = document.createElement('div');
      row.className = 'check-row ' + c.status;
      const ic = c.status === 'ok' ? '✓' : c.status === 'fixable' ? '⚙' : c.status === 'warn' ? '!' : '✕';
      row.innerHTML = `
        <div class="check-dot">${ic}</div>
        <div class="check-body">
          <div class="check-top">
            <span class="check-label">${esc(c.label)}</span>
            <span class="check-sum">${esc(c.summary)}</span>
          </div>
          <div class="check-detail" title="${esc(c.detail)}">${esc(c.detail)}</div>
        </div>
      `;
      if (c.action_id && c.action_label) {
        const abtn = document.createElement('button');
        abtn.className = 'btn xs ' + (c.status === 'error' ? 'danger' : c.status === 'warn' ? 'brass-outline' : 'ghost');
        abtn.textContent = c.action_label;
        abtn.disabled = disabled;
        abtn.onclick = () => runCheckAction(c.action_id);
        row.appendChild(abtn);
      }
      cl.appendChild(row);
    });

    const logs = job.logs || [];
    $('logCount').textContent = `(${logs.length})`;
    const lb = $('logBox');
    const txt = logs.length ? logs.join('\n') : 'No activity yet.';
    if (lb.textContent !== txt) {
      lb.textContent = txt;
      lb.scrollTop = lb.scrollHeight;
    }
  }

  async function refresh() {
    try {
      const data = await api('/api/status');
      render(data.status, data.job);
      scheduleNextPoll();
    } catch (e) {
      showToast('Status check failed: ' + e.message);
      scheduleNextPoll();
    }
  }

  function scheduleNextPoll() {
    clearTimeout(S.pollTimer);
    if (S.preview) return;
    const ms = S.job && S.job.active ? 100 : 2000;
    S.pollTimer = setTimeout(pollTick, ms);
  }

  async function pollTick() {
    if (S.job && S.job.active) {
      try {
        const j = await api('/api/job');
        const wasActive = S.job.active;
        render(S.status, j);
        if (wasActive && !j.active) {
          await refresh();
          return;
        }
      } catch (_) {}
      scheduleNextPoll();
    } else {
      await refresh();
    }
  }

  async function runCheckAction(id) {
    if (id === 'browse') return doBrowse();
    if (id === 'kill_deadlock') return doKillDeadlock();
    if (id === 'install_deps') return doDeps();
    if (id === 'elevate') return doElevate();
    if (id === 'steam_verify') {
      try { await api('/api/open', 'POST', { kind: 'steam_verify' }); } catch (e) { showToast(e.message); }
    }
  }

  async function doBrowse() {
    S.busyAction = true;
    try {
      const res = await api('/api/browse', 'POST', {});
      if (res.ok && res.status) {
        render(res.status, S.job);
        showToast('Deadlock folder updated');
      }
    } catch (e) {
      showToast(e.message);
    } finally {
      S.busyAction = false;
      refresh();
    }
  }

  async function doKillDeadlock() {
    try {
      await api('/api/kill-deadlock', 'POST', {});
      showToast('Closed Deadlock');
      await refresh();
    } catch (e) {
      showToast(e.message);
    }
  }

  async function doElevate() {
    try {
      await api('/api/elevate', 'POST', {});
    } catch (e) {
      showToast('Elevation cancelled or failed: ' + e.message);
    }
  }

  function startInstallRequest(forceMismatch) {
    return api('/api/install', 'POST', {
      allow_mismatch: !!forceMismatch || S.opts.allow_mismatch,
      auto_configure: S.opts.auto_configure,
      verify_md5: S.opts.verify_md5,
      preserve_mods: S.opts.preserve_mods,
    }).then((res) => {
      render(S.status, res.job);
      scheduleNextPoll();
    }).catch((e) => {
      showToast(e.message);
    });
  }

  function doInstall(forceMismatch = false) {
    const mismatchNeedsPrompt =
      S.status && S.status.stock_map_mismatch && !forceMismatch && !S.opts.allow_mismatch;
    if (mismatchNeedsPrompt) {
      const mmv = mismatchMaps(S.status).map((m) => m.id + '.vpk');
      const names = joinLabels(mmv.length ? mmv : ['dl_midtown.vpk']);
      const plural = mmv.length > 1;
      openModal({
        tag: 'STOCK MAP WARNING',
        title: `Stock ${names} ${plural ? 'Were' : 'Was'} Modified or Updated`,
        body: `Your stock ${names} ${plural ? 'do' : 'does'} not match Valve's baseline for this build. Verifying in Steam is recommended, or you can install anyway.`,
        actions: [
          { label: 'Cancel', cls: 'ghost' },
          { label: 'Verify in Steam', cls: 'brass-outline', onClick: () => runCheckAction('steam_verify') },
          { label: 'Install Anyway', cls: 'primary', onClick: () => doInstall(true) },
        ],
      });
      return;
    }

    const others = (S.status && S.status.other_mods) || [];
    if (!S.opts.preserve_mods && others.length > 0 && !forceMismatch) {
      openModal({
        tag: 'CLEAN ADDONS WARNING',
        title: `Clear ${others.length} Other Mod(s) Before Install?`,
        body: 'Preserve Other Mods is turned off in Advanced Settings. Continuing will remove existing addons before installing Project Sol.',
        actions: [
          { label: 'Cancel', cls: 'ghost' },
          { label: 'Clear & Install', cls: 'danger', onClick: () => startInstallRequest(forceMismatch) },
        ],
      });
      return;
    }

    startInstallRequest(forceMismatch);
  }

  async function doDeps() {
    try {
      const res = await api('/api/install-deps', 'POST', {});
      render(S.status, res.job);
      showToast('Addon loader configured');
      scheduleNextPoll();
    } catch (e) {
      showToast(e.message);
    }
  }

  async function doVerify() {
    try {
      const res = await api('/api/verify', 'POST', {});
      render(S.status, res.job);
      if (!S.expanded || S.activeTab !== 'diagnostics') {
        await setExpanded(true, 'diagnostics');
      }
      scheduleNextPoll();
    } catch (e) {
      showToast(e.message);
    }
  }

  function confirmUninstall() {
    const others = (S.status && S.status.other_mods) || [];
    let note;
    if (!S.opts.preserve_mods && others.length > 0) {
      note = `Project Sol and your ${others.length} other addon mod(s) will be removed (Preserve Other Mods is off), and vanilla gameinfo.gi will be restored.`;
    } else if (others.length > 0) {
      note = `Project Sol will be removed while keeping your ${others.length} other addon mod(s) active.`;
    } else {
      note = 'Project Sol will be removed cleanly and Deadlock restored to vanilla.';
    }
    openModal({
      tag: 'UNINSTALL PROJECT SOL',
      title: 'Uninstall Project Sol?',
      body: note,
      actions: [
        { label: 'Cancel', cls: 'ghost' },
        {
          label: 'Uninstall',
          cls: 'danger',
          onClick: async () => {
            try {
              const res = await api('/api/uninstall', 'POST', {
                preserve_mods: S.opts.preserve_mods,
              });
              render(S.status, res.job);
              scheduleNextPoll();
            } catch (e) {
              showToast(e.message);
            }
          },
        },
      ],
    });
  }

  // Advanced Drawer & Options Wire-up
  $('btnAdvanced').onclick = () => setExpanded(!S.expanded);
  $('settingsBadge').onclick = () => setExpanded(true, 'settings');
  $('tabSettings').onclick = () => {
    S.activeTab = 'settings';
    syncDrawerUI();
  };
  $('tabDiagnostics').onclick = () => {
    S.activeTab = 'diagnostics';
    syncDrawerUI();
  };
  ['pillGame', 'pillStock', 'pillMods'].forEach((id) => {
    $(id).onclick = () => {
      if (id === 'pillGame' && S.status && !S.status.deadlock_dir) {
        doBrowse();
      } else {
        setExpanded(true, 'diagnostics');
      }
    };
  });

  function bindOpt(id, key) {
    $(id).onchange = () => {
      S.opts[key] = $(id).checked;
      saveOpts(S.opts);
      if (S.status && S.job) render(S.status, S.job);
      else syncSettingsUI();
    };
  }
  bindOpt('optAutoConfigure', 'auto_configure');
  bindOpt('optVerifyMD5', 'verify_md5');
  bindOpt('optPreserveMods', 'preserve_mods');
  bindOpt('optAllowMismatch', 'allow_mismatch');

  $('btnResetDefaults').onclick = () => {
    S.opts = { ...DEFAULT_OPTS };
    saveOpts(S.opts);
    if (S.status && S.job) render(S.status, S.job);
    else syncSettingsUI();
    showToast('Restored recommended settings');
  };

  $('btnReinstall').onclick = () => doInstall(false);
  $('btnLocate').onclick = doBrowse;
  $('btnUninstall').onclick = confirmUninstall;
  $('btnBrowse').onclick = doBrowse;
  $('btnRefresh').onclick = refresh;
  $('btnVerify').onclick = doVerify;
  $('btnSetupDeps').onclick = doDeps;
  $('btnOpenFolder').onclick = () => api('/api/open', 'POST', { kind: 'deadlock_dir' }).catch((e) => showToast(e.message));
  $('btnOpenAddons').onclick = () => api('/api/open', 'POST', { kind: 'addons_dir' }).catch((e) => showToast(e.message));
  $('chipMD5').onclick = async () => {
    const full = $('chipMD5').dataset.full;
    if (full && navigator.clipboard) {
      await navigator.clipboard.writeText(full).catch(() => {});
      showToast('Copied MD5: ' + full);
    }
  };
  $('btnCopyLog').onclick = async () => {
    const txt = $('logBox').textContent || '';
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(txt).catch(() => {});
      showToast('Activity log copied');
    }
  };
  $('modalBackdrop').onclick = (e) => {
    if (e.target === $('modalBackdrop')) closeModal();
  };

  setInterval(() => {
    if (!S.preview) fetch('/api/heartbeat', { method: 'POST' }).catch(() => {});
  }, 5000);

  refresh();
})();
