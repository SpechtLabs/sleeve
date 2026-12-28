/* sleeve prototype. Invented data, no network, works from file://. */
(() => {
  const $ = (s, r = document) => r.querySelector(s);
  const params = new URLSearchParams(location.search);
  const root = document.documentElement;
  const setTheme = (t) => { root.dataset.theme = t; };
  setTheme(params.get("theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"));

  /* Abstract covers, drawn from a seed so an album always looks the same. */
  const palettes = [
    ["#1d3b53", "#f2c14e", "#f4f1e8"], ["#e8e4d8", "#c8352b", "#1b1b1b"], ["#2f4f3a", "#e9b7a0", "#f5f0e1"],
    ["#f0b429", "#1f2a44", "#f7f3e9"], ["#5b2a3c", "#e6d3b3", "#d96c4f"], ["#c9d6d3", "#274046", "#e05a3a"],
    ["#22252b", "#d7d2c4", "#3f7fbf"], ["#e7ded0", "#35524a", "#b8862b"], ["#0f5c63", "#f3e9d2", "#f08a4b"],
  ];
  const hash = (s) => [...s].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7);
  const pal = (seed) => palettes[hash(seed) % palettes.length];
  function cover(seed) {
    const [bg, fg, ac] = pal(seed);
    const k = hash(seed + "x") % 5;
    const a = (hash(seed + "y") % 40) + 20;
    let art = "";
    if (k === 0) art = [44, 34, 24, 14].map((r, i) => `<circle cx="${a + 10}" cy="58" r="${r}" fill="${i % 2 ? bg : fg}"/>`).join("") + `<circle cx="${a + 10}" cy="58" r="5" fill="${ac}"/>`;
    if (k === 1) art = [0, 1, 2, 3, 4, 5].map((i) => `<rect x="${-20 + i * 24}" y="-20" width="11" height="160" fill="${i === 3 ? ac : fg}" transform="rotate(${a - 20} 50 50)"/>`).join("");
    if (k === 2) art = `<circle cx="50" cy="62" r="${a / 2 + 14}" fill="${ac}"/><rect y="62" width="100" height="38" fill="${fg}"/><rect y="70" width="100" height="3" fill="${bg}"/><rect y="80" width="100" height="5" fill="${bg}"/>`;
    if (k === 3) art = Array.from({ length: 25 }, (_, i) => `<circle cx="${14 + (i % 5) * 18}" cy="${14 + Math.floor(i / 5) * 18}" r="${(hash(seed + i) % 6) + 2}" fill="${hash(seed + i) % 7 === 0 ? ac : fg}"/>`).join("");
    if (k === 4) art = `<polygon points="0,100 100,${a} 100,100" fill="${fg}"/><rect x="${a}" y="12" width="26" height="26" fill="${ac}"/>`;
    return `<span class="cover" aria-hidden="true"><svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid slice"><rect width="100" height="100" fill="${bg}"/>${art}</svg></span>`;
  }
  const edge = (seed) => `<span class="edge" style="background:${pal(seed)[0]}"></span>`;
  const tick = `<svg viewBox="0 0 14 14" aria-hidden="true"><path d="M2 7.5 5.5 11 12 3.5" fill="none" stroke="currentColor" stroke-width="2.2"/></svg>`;
  const hm = `<svg viewBox="0 0 14 14" aria-hidden="true"><circle cx="7" cy="7" r="5.5" fill="none" stroke="currentColor" stroke-width="2"/></svg>`;
  const playBtn = (what) => `<button class="play" title="Play 20 seconds" aria-label="Play 20 seconds of ${what}"><svg viewBox="0 0 10 10" aria-hidden="true"><path d="M2 1v8l7-4z" fill="currentColor"/></svg></button>`;

  /* The count. Terms always add up to the total. */
  const terms = [
    ["shelved", "shelved", "#history"], ["waiting", "waiting for you", "#inbox"], ["attic", "in the attic", "#attic"],
    ["bad", "damaged", "#attic"], ["working", "still working", null], ["stopped", "stopped, safe in incoming", null],
  ];
  function count(c, unit = "files") {
    const total = terms.reduce((n, [k]) => n + (c[k] || 0), 0);
    const live = terms.filter(([k]) => c[k]);
    const bar = live.map(([k]) => `<span class="seg-${k}" style="flex:${c[k]}"></span>`).join("");
    const sum = live.map(([k, label, href], i) => `<span class="op">${i ? "+" : "="}</span><span class="term"><i class="seg-${k}"></i>${href ? `<a href="${href}">${c[k]} ${label}</a>` : `${c[k]} ${label}`}</span>`).join("");
    return `<div class="count"><div class="bar" aria-hidden="true">${bar}</div><p class="sum"><span class="total">${total} ${total === 1 ? unit.replace(/s$/, "") : unit}</span>${sum}</p></div>`;
  }
  const steps = ["Receive", "Check", "Identify", "Tag", "Verify", "Shelve"];
  const stepList = (now) => `<ol class="steps" aria-label="Step ${now + 1} of 6: ${steps[now]}">${steps.map((s, i) => `<li class="${i < now ? "done" : i === now ? "now" : ""}">${s}</li>`).join("")}</ol>`;

  const spine = (o) => `<${o.href ? `a href="${o.href}"` : "div"} class="spine ${o.cls || ""}" ${o.current ? 'aria-current="true"' : ""}>${edge(o.seed)}${cover(o.seed)}<span><span class="who">${o.who}</span><span class="what">${o.what}</span>${o.sub ? `<span class="what t-small ${o.subcls || "quiet"}">${o.sub}</span>` : ""}</span>${o.meta ? `<span class="meta">${o.meta}</span>` : ""}</${o.href ? "a" : "div"}>`;

  /* ---------- Drop ---------- */
  function drop(state) {
    const zone = `
      <div class="dropzone" id="zone">
        <div class="sleeve-art" aria-hidden="true"><svg viewBox="0 0 200 200">
          <g class="disc"><circle cx="150" cy="100" r="78" fill="var(--ink)"/><circle cx="150" cy="100" r="26" fill="var(--well)"/><circle cx="150" cy="100" r="5" fill="var(--paper)"/></g>
          <rect x="4" y="12" width="160" height="176" fill="var(--paper)" stroke="var(--ink)" stroke-width="3"/>
          <circle cx="84" cy="100" r="30" fill="var(--ink)"/><circle cx="84" cy="100" r="9" fill="var(--well)"/></svg></div>
        <div>
          <h1 class="t-page" id="zone-title">Drop music here, then walk away</h1>
          <p class="lede" style="margin-top:12px">An album folder, a single file or a whole pile of them. sleeve works out which it is, and only asks when it isn't sure.</p>
          <div class="actions"><button class="btn primary">Choose a folder</button><button class="btn">Choose files</button></div>
          <p class="t-small quiet" style="margin-top:12px">You can drop anywhere on this page. Nothing reaches your library until it's checked twice.</p>
        </div>
      </div>`;
    if (state === "empty") return zone + `<section><div class="sec-head"><h2 class="t-head">Nothing running</h2></div><div class="empty"><p>Drops show up here with a count of every file, so you can see where each one went.</p><p class="quiet">Rip software can also write into the watched folder <span class="path">/media/.sleeve/incoming</span>. sleeve picks a folder up once it has been still for a minute.</p></div></section>`;
    const failed = state === "failed" ? `
      <li class="job"><div class="job-head"><h3 class="t-sub">Glasshouse Weather</h3><span class="t-small quiet">dropped 14:31, 14 files</span></div>
        <div class="note bad" role="alert"><div><b>The tagged copy didn't match the original, so sleeve stopped.</b>Your library is unchanged and your 14 files are safe in incoming. This usually means the disk hiccuped while writing. <span style="display:flex;gap:12px;margin-top:10px;flex-wrap:wrap"><button class="btn">Try again from Tag</button><button class="btn">Move the files to the attic</button></span></div></div>
        ${count({ stopped: 14 })}</li>
      <li class="job"><div class="job-head"><h3 class="t-sub">Signal Fires</h3><span class="t-small quiet">upload stopped at 7 of 12 files</span></div>
        <div class="note bad"><div><b>The upload broke off when the connection dropped.</b>The 7 files that arrived are kept. Drop the same folder again and sleeve sends only the 5 that are missing.</div></div></li>` : "";
    return zone + `
      <section aria-live="polite"><div class="sec-head"><h2 class="t-head">Working now</h2><span class="t-small quiet">You can close this page. The work carries on.</span></div>
      <ul>${failed}
        <li class="job"><div class="job-head"><h3 class="t-sub">Recovered pile</h3><span class="t-small quiet">dropped 13:02, 214 files, about 25 minutes left</span></div>
          ${stepList(2)}${count({ shelved: 121, waiting: 31, attic: 29, bad: 1, working: 32 })}
          <p class="t-small quiet">Sorted into 14 albums and 9 singles so far. 29 second copies went to the attic. 6 other files (pictures, a text file) were counted and not opened.</p></li>
        <li class="job"><div class="job-head"><h3 class="t-sub">CD rips, March</h3><span class="t-small quiet">dropped 14:20, 3 albums, 38 files, about 4 minutes left</span></div>
          ${stepList(4)}${count({ shelved: 13, waiting: 13, working: 12 })}
          <p class="t-small quiet">Now verifying Night Ferry Timetable, track 5 of 12.</p></li>
      </ul></section>
      <section><div class="sec-head"><h2 class="t-head">Finished today</h2><a class="link t-small" href="#history">All history</a></div>
      <ul>
        <li class="job"><div class="job-head"><h3 class="t-sub">Lanterns (Wren Okafor vocal cover).opus</h3><span class="t-small quiet">dropped 12:47, done in 40 seconds</span></div>${count({ waiting: 1 })}</li>
        <li class="job"><div class="job-head"><h3 class="t-sub">Low Sun Motel</h3><span class="t-small quiet">dropped 11:15, done in 6 minutes</span></div>${count({ shelved: 11 })}
          <p class="t-small quiet">Shelved as The Paper Meridians, Low Sun Motel (2006). <a class="link" href="#history/low-sun">See the evidence</a></p></li>
      </ul></section>`;
  }

  /* ---------- Inbox ---------- */
  const cases = [
    { id: "editions", seed: "Salt Year", who: "Vesper Lanes", what: "Salt Year", ask: "Which edition is this?" },
    { id: "single", seed: "Wren Lanterns", who: "Harbour Static?", what: "Lanterns (Wren Okafor vocal cover)", ask: "Who made this recording?" },
    { id: "pile", seed: "pile", who: "Recovered pile", what: "31 files with a suggestion", ask: "Accept these together?" },
    { id: "quality", seed: "Understudy", who: "Kiln & Tide", what: "Understudy", ask: "Replace your MP3 with this FLAC?" },
  ];
  const T = ["Salt Year", "Tin Roof Hymn", "Causeway", "A Map of the Reservoir", "Half Light", "Brine", "Quarry Song", "The Long Field", "Ninety Days", "Understorey", "Pilot Whale", "Closing the Gate"];
  const L = ["3:58", "4:12", "3:31", "5:02", "2:47", "4:40", "3:15", "6:21", "3:44", "4:05", "3:52", "5:36"];
  let picked = 1;
  function editions() {
    const cands = [
      { name: "Salt Year", sub: "2009, CD, 12 tracks", fit: "12 of your 13 files fit. 1 file is left over." },
      { name: "Salt Year (Japan edition)", sub: "2009, CD, 14 tracks", fit: "All 13 files fit. Track 14 is missing.", sug: true },
      { name: "Salt Year (10th anniversary)", sub: "2019, 2 CDs, 18 tracks", fit: "All 13 files fit. 5 tracks are missing, 3 lengths differ." },
    ];
    const cell = (c, txt, cls = "") => `<td class="c ${cls} ${c === picked ? "picked" : ""}">${txt}</td>`;
    const same = `<span class="same">same</span>`;
    const row = (n, title, len, cs) => `<tr><td class="file"><span class="quiet num">${String(n).padStart(2, "0")}</span>&ensp;${title}<span class="len num">${len}</span></td>${cs.map((x, c) => cell(c, x[0], x[1])).join("")}</tr>`;
    const head = cands.map((c, i) => `<th scope="col" class="cand ${i === picked ? "picked" : ""}"><label><input type="radio" name="candm" value="${i}" ${i === picked ? "checked" : ""}><b>${c.name}</b><span>${c.sub}</span><span>${c.fit}</span>${c.sug ? `<span style="color:var(--ink);font-weight:650">Suggested: it explains every file.</span>` : ""}</label></th>`).join("");
    return `
      <div class="case-head">${cover("Salt Year")}<div>
        <h1 class="t-page">Which edition is this?</h1>
        <p class="lede" style="margin-top:8px">Your 13 files fit three editions of Salt Year by Vesper Lanes. The audio can't tell them apart, so this one is yours to call.</p>
        <p class="facts"><span>Folder: Vesper Lanes - Salt Year</span><span>13 FLAC files, 16 bit, 44.1 kHz</span><span>From “CD rips, March”, 14:20</span></p></div></div>
      <fieldset class="cand-list"><legend class="sr">Candidates</legend>${cands.map((c, i) => `<label><input type="radio" name="cand" value="${i}" ${i === picked ? "checked" : ""}><b>${c.name}</b><span>${c.sub}. ${c.fit}${c.sug ? " sleeve's suggestion." : ""}</span></label>`).join("")}</fieldset>
      <div class="matrix-wrap"><table class="matrix"><thead><tr><th scope="col" style="vertical-align:bottom;padding-bottom:10px">Your files</th>${head}</tr></thead><tbody>
        ${row(1, T[0], L[0], [[same], [same], [same]])}
        <tr class="fold"><td colspan="4"><button class="link" id="unfold">Tracks 2 to 7 are the same in all three. Show them</button></td></tr>
        ${row(8, T[7], L[7], [[same], [same], ["6:48, yours is 27 s shorter", "diff"]])}
        ${row(9, T[8], L[8], [[same], [same], [same]])}
        ${row(10, T[9], L[9], [[same], [same], ["4:11, yours is 6 s shorter", "diff"]])}
        ${row(11, T[10], L[10], [[same], [same], [same]])}
        ${row(12, T[11], L[11], [[same], [same], ["5:49, yours is 13 s shorter", "diff"]])}
        ${row(13, "Causeway (demo)", "3:20", [["not on this edition", "diff"], [same], [same]])}
        <tr><td class="quiet">no file</td>${cell(0, "")}${cell(1, "14&ensp;Winter Kitchen <span class='len'>4:27</span><br><span class='t-small'>would be listed as a gap</span>", "diff")}${cell(2, "14 to 18, five tracks<br><span class='t-small'>would be listed as gaps</span>", "diff")}</tr>
      </tbody></table></div>
      <div class="decide">
        <button class="btn primary" data-act="File">File as ${cands[picked].name} <kbd>↵</kbd></button>
        <div class="rest"><button class="link" data-dialog="mb">Paste a MusicBrainz link <kbd>L</kbd></button><button class="link" data-act="Kept the tags of">Keep my tags <kbd>T</kbd></button><button class="link" data-act="Moved to the attic:">Move to the attic <kbd>X</kbd></button></div>
      </div>
      <p class="t-small quiet">Whatever you choose can be undone from History. Choosing files the album, tags it and lists any gap; it deletes nothing.</p>`;
  }
  function single() {
    return `
      <div class="case-head">${cover("Wren Lanterns")}<div>
        <h1 class="t-page">Who made this recording?</h1>
        <p class="lede" style="margin-top:8px">MusicBrainz doesn't know this one. The fingerprint is close to Lanterns by Harbour Static, but the length is 14 seconds off and the file name says it's a cover.</p>
        <p class="facts"><span>Lanterns (Wren Okafor vocal cover).opus</span><span>Opus, 3:41</span><span>Dropped today, 12:47</span></p></div></div>
      <div class="pair">
        <div class="copy"><h2 class="t-sub" style="display:flex;gap:10px;align-items:center">${playBtn("your file")}Your file</h2>
          <dl class="kv"><dt>Artist tag</dt><dd class="diffv">Harbour Static</dd><dt>Title tag</dt><dd class="diffv">Lanterns (Wren Okafor vocal cover)</dd><dt>Length</dt><dd class="num diffv">3:41</dd></dl></div>
        <div class="copy"><h2 class="t-sub">sleeve's suggestion</h2>
          <dl class="kv"><dt>Artist</dt><dd><input class="field" value="Wren Okafor" aria-label="Artist"></dd><dt>Title</dt><dd><input class="field" value="Lanterns" aria-label="Title"></dd><dt>Goes to</dt><dd class="path">Wren Okafor/Singles/Lanterns.opus</dd></dl>
          <p class="why">In a cover's file name the performer is the artist. The original by Harbour Static runs 3:55.</p></div>
      </div>
      <div class="rulebox"><label style="display:flex;gap:10px;align-items:start"><input type="checkbox" class="check" checked style="margin-top:3px"><span><b>Do this for every file like it.</b> Names ending in <code>(Wren Okafor vocal cover)</code>: artist Wren Okafor, title is the part before the bracket.</span></label>
        <p class="t-small quiet">3 more files waiting in the recovered pile match this rule and would go through now. A rule never overrides a fingerprint that says otherwise. You can switch rules off under <a class="link" href="#rules">Rules</a>.</p></div>
      <div class="decide">
        <button class="btn primary" data-act="Filed">File as a single and save the rule <kbd>↵</kbd></button>
        <div class="rest"><button class="link" data-dialog="mb">Paste a MusicBrainz link <kbd>L</kbd></button><button class="link" data-act="Kept the tags of">Keep my tags <kbd>T</kbd></button><button class="link" data-act="Moved to the attic:">Move to the attic <kbd>X</kbd></button></div>
      </div>`;
  }
  function pile() {
    const rows = [
      ["06 Track 6 (1).mp3", "Harbour Static", "Night Ferry Timetable, track 6: Slipway", "Fingerprint and length agree. The album tag is empty.", 1],
      ["f_00412.mp3", "Tolliver Finch", "Signal Fires, track 2: Ash Wednesday Radio", "Fingerprint and length agree. Fills a gap in an album you have.", 1],
      ["f_00413.mp3", "Tolliver Finch", "Signal Fires, track 9: Borrowed Coat", "Fingerprint and length agree. Fills a gap in an album you have.", 1],
      ["Odile Marrow - Greenhouse (live).mp3", "Odile Marrow", "Single: Greenhouse (live)", "The tags and the name agree. MusicBrainz lists only the studio version.", 1],
      ["Unknown Artist - Track 03.mp3", "Nordlicht Sampler 2005", "Keep the tags: Various Artists, track 3", "MusicBrainz has no entry for this sampler. 8 other files carry the same album tag.", 1],
      ["f_00520.mp3", "", "No suggestion", "The fingerprint is unknown and the file has no tags. 2:58 long.", 0],
    ];
    return `
      <div class="case-head">${cover("pile")}<div>
        <h1 class="t-page">Accept these 28 together?</h1>
        <p class="lede" style="margin-top:8px">The recovered pile left 31 files sleeve wasn't sure about. For 28 it has a suggestion and says why. Untick what looks wrong and decide those one by one.</p>
        <p class="facts"><span>From “Recovered pile”, 13:02</span><span>183 other files went through on their own</span></p></div></div>
      <div class="matrix-wrap"><table class="bulk"><thead><tr><th><input type="checkbox" class="check" checked aria-label="Select all 28 suggestions"></th><th scope="col">File</th><th scope="col">Suggestion</th><th scope="col">Why sleeve thinks so</th></tr></thead><tbody>
        ${rows.map((r) => `<tr><td>${r[4] ? `<input type="checkbox" class="check" checked aria-label="Accept the suggestion for ${r[0]}">` : ""}</td><td><span style="display:flex;gap:10px;align-items:center">${playBtn(r[0])}<span>${r[1] || "<span class='ask'>Needs you</span>"}<span class="from">${r[0]}</span></span></span></td><td>${r[4] ? r[2] : `<a class="link" href="#inbox/single">Decide this one</a>`}</td><td class="why">${r[3]}</td></tr>`).join("")}
        <tr class="fold"><td colspan="4"><button class="link">25 more files. Show them</button></td></tr>
      </tbody></table></div>
      <div class="decide"><button class="btn primary" data-act="Accepted 28 suggestions from">Accept 28 suggestions <kbd>↵</kbd></button>
        <div class="rest"><span class="t-small quiet">The 3 without a suggestion stay in the inbox.</span><button class="link" data-act="Moved to the attic:">Move all 31 to the attic</button></div></div>`;
  }
  function quality() {
    const spec = (cut) => `<svg class="spec" viewBox="0 0 220 64" preserveAspectRatio="none" role="img" aria-label="Loudness by pitch. ${cut ? "The treble stops sharply at 16 kHz." : "The treble runs out gently near 20 kHz."}">
      <path d="${cut ? "M0 60 L0 14 C40 10 90 20 150 26 L158 28 L160 60 Z" : "M0 60 L0 14 C40 10 90 20 150 30 C175 36 195 46 206 60 Z"}" fill="currentColor" opacity="0.85"/>
      <line x1="0" y1="60.5" x2="220" y2="60.5" stroke="currentColor"/>${cut ? `<line x1="160" y1="4" x2="160" y2="60" stroke="var(--sticker)" stroke-width="2.5"/>` : ""}</svg>
      <p class="t-small quiet" style="display:flex;justify-content:space-between"><span>bass</span><span>${cut ? "stops at 16 kHz" : ""}</span><span>22 kHz</span></p>`;
    return `
      <div class="case-head">${cover("Understudy")}<div>
        <h1 class="t-page">Replace your MP3 with this FLAC?</h1>
        <p class="lede" style="margin-top:8px">The new copy of Understudy by Kiln & Tide is lossless on paper, but its treble stops dead at 16 kHz, the way an MP3's does. It may be an MP3 that someone converted.</p>
        <p class="facts"><span>Same album, same 10 recordings</span><span>From “CD rips, March”, 14:20</span></p></div></div>
      <div class="pair">
        <div class="copy"><h2 class="t-sub" style="display:flex;gap:10px;align-items:center">${playBtn("the copy on your shelf")}On your shelf</h2>
          <dl class="kv"><dt>Format</dt><dd>MP3, 320 kbit/s</dd><dt>Size</dt><dd class="num">96 MB</dd><dt>Tracks</dt><dd>10 of 10, no faults</dd><dt>Shelved</dt><dd>3 February 2025</dd></dl>${spec(true)}</div>
        <div class="copy"><h2 class="t-sub" style="display:flex;gap:10px;align-items:center">${playBtn("the new copy")}New copy</h2>
          <dl class="kv"><dt>Format</dt><dd class="diffv">FLAC, 16 bit, 44.1 kHz</dd><dt>Size</dt><dd class="num diffv">287 MB</dd><dt>Tracks</dt><dd>10 of 10, no faults</dd><dt>Dropped</dt><dd>today, 14:20</dd></dl>${spec(true)}</div>
      </div>
      <p class="why" style="max-width:68ch">A real CD rip would carry sound up to about 20 kHz. Both copies stop at the same place, so the FLAC is three times the size and probably no better.</p>
      <div class="decide"><button class="btn primary" data-act="Kept your MP3 of">Keep my MP3, new copy to the attic <kbd>↵</kbd></button>
        <div class="rest"><button class="link" data-act="Replaced the MP3 of">Replace with the FLAC</button><button class="link" data-act="Kept both copies of">Keep both as separate editions</button></div></div>`;
  }
  const caseView = { editions, single, pile, quality };
  function inbox(sub) {
    if (sub === "empty") return `<div class="page-head"><h1 class="t-page">Nothing is waiting for you</h1><p class="lede">sleeve only asks when the evidence disagrees. Everything dropped so far went through on its own or has been decided.</p><p><a class="btn" href="#history">See what it did</a></p></div>`;
    const current = caseView[sub] ? sub : null;
    const list = cases.map((c) => spine({ href: `#inbox/${c.id}`, seed: c.seed, who: c.who, what: c.what, sub: c.ask, subcls: "ask", current: c.id === current }));
    return `<div class="inbox ${current ? "has-case" : ""}">
      <div class="queue-col"><div class="page-head" style="margin-bottom:16px"><h2 class="t-head">4 waiting for you</h2><p class="t-small quiet">Oldest first. <kbd>J</kbd> <kbd>K</kbd> to move. <a class="link" href="#rules">2 rules</a> are answering for you.</p></div>
        <nav class="queue" aria-label="Waiting for you">${list.join("")}</nav></div>
      <article class="case" aria-live="polite"><a class="link back" href="#inbox">Back to the 4 waiting</a>${current ? caseView[current]() : ""}</article></div>`;
  }
  function rules() {
    const r = (on, when, then, n) => `<tr><td><input type="checkbox" class="check" ${on ? "checked" : ""} aria-label="Rule is on"></td><td>${when}</td><td>${then}</td><td class="num quiet">${n}</td><td><button class="link">Delete</button></td></tr>`;
    return `<div class="page-head"><a class="link" href="#inbox">Back to the inbox</a><h1 class="t-page">Rules that answer for you</h1><p class="lede">Each rule began as a decision you made in the inbox. A rule steps aside when a fingerprint contradicts it, and the file comes to you instead.</p></div>
      <div class="matrix-wrap"><table><thead><tr><th>On</th><th>When a file name</th><th>sleeve files it as</th><th>Used</th><th></th></tr></thead><tbody>
      ${r(1, "ends in <b>(Wren Okafor vocal cover)</b>", "Artist Wren Okafor. Title is the part before the bracket.", "11 times")}
      ${r(1, "carries the album tag <b>Nordlicht Sampler 2005</b>", "Keep the existing tags. Album artist Various Artists.", "9 times")}
      </tbody></table></div>`;
  }

  /* ---------- History ---------- */
  const li = (t, cls = "") => `<li class="${cls}">${cls ? hm : tick}<span>${t}</span></li>`;
  function history(sub) {
    if (sub === "empty") return `<div class="page-head"><h1 class="t-page">Nothing has happened yet</h1><p class="lede">Every import, decision and undo is listed here with the evidence behind it.</p><p><a class="btn primary" href="#drop">Drop some music</a></p></div>`;
    const detail = sub === "low-sun" || sub === "undone";
    const evidence = `
      <div class="evidence">${cover("Low Sun Motel")}<div class="liner">
        <h2 class="t-head">The Paper Meridians, Low Sun Motel (2006)</h2>
        <ul class="liner">
          ${li("<b>Identified by disc layout.</b> The 11 track lengths match a MusicBrainz disc to the exact sector, and the titles agree.")}
          ${li("<b>Checked.</b> All 11 files decode without faults.")}
          ${li("<b>Verified.</b> After tagging, the audio is identical to what you dropped, sample for sample.")}
          ${li("<b>Shelved.</b> <span class='path'>The Paper Meridians/Low Sun Motel (2006)/</span> 11 FLAC files, 312 MB, with cover.")}
          ${li("<b>Replaced a worse copy.</b> Your MP3 version (192 kbit/s, 11 tracks) moved to the attic.", "hm")}
        </ul>
        ${sub === "undone" ? `<div class="note"><div><b>Undone today at 15:02.</b>The FLAC copy is in the attic and your MP3 copy is back on the shelf. <button class="link" data-go="#history/low-sun">Redo the import</button></div></div>` :
        `<div style="display:flex;flex-wrap:wrap;gap:12px;align-items:center"><button class="btn" data-go="#history/undone">Undo this import</button><span class="t-small quiet">Moves these 11 files to the attic and puts your MP3 copy back.</span></div>`}
        <p class="t-small"><a class="link" href="#">Open the release on MusicBrainz</a></p>
      </div></div>`;
    const day = (title, drops) => `<section><div class="sec-head"><h2 class="t-head">${title}</h2></div>${drops}</section>`;
    return `<div class="page-head"><h1 class="t-page">What sleeve did, and why</h1><div class="row"><p class="lede">Every album links to its evidence. Anything here can be taken back.</p><input class="field" style="max-width:260px" placeholder="Find an artist or album" aria-label="Find in history"></div></div>
      ${day("Today", `
        <div class="job"><div class="job-head"><h3 class="t-sub">Low Sun Motel</h3><span class="t-small quiet">dropped 11:15</span></div>${count({ shelved: 11 })}</div>
        ${spine({ href: detail ? "#history" : "#history/low-sun", seed: "Low Sun Motel", who: "The Paper Meridians", what: "Low Sun Motel (2006)", sub: sub === "undone" ? "Undone at 15:02. MP3 copy back on the shelf." : "Disc layout matched. Replaced an MP3 copy.", meta: "11 tracks, FLAC", cls: sub === "undone" ? "undone" : "", current: detail })}
        ${detail ? evidence : ""}
        <div class="job"><div class="job-head"><h3 class="t-sub">Recovered pile</h3><span class="t-small quiet">dropped 13:02, still working</span></div>${count({ shelved: 121, waiting: 31, attic: 29, bad: 1, working: 32 })}</div>
        ${spine({ href: "#history/low-sun", seed: "Night Ferry Timetable", who: "Harbour Static", what: "Night Ferry Timetable (2014)", sub: "11 of 12 tracks, rebuilt from the pile by fingerprint. Track 6 is waiting in the inbox.", meta: "11 tracks, MP3" })}
        ${spine({ href: "#history/low-sun", seed: "Signal Fires", who: "Tolliver Finch", what: "Signal Fires (2003)", sub: "Filled 4 gaps in an album you had. 2 gaps left.", meta: "4 tracks, MP3" })}
        ${spine({ href: "#history/low-sun", seed: "Glasshouse Weather", who: "Odile Marrow", what: "Singles: Greenhouse, Tidewrack", sub: "Fingerprint, artist, title and length agree.", meta: "2 tracks, MP3" })}
        <p class="t-small" style="padding:10px 0"><button class="link">11 more albums and 7 singles from this pile</button></p>`)}
      ${day("Yesterday", `
        ${spine({ href: "#history/low-sun", seed: "rule", who: "You", what: "Made a rule from a decision", sub: "Names ending in (Wren Okafor vocal cover): artist Wren Okafor.", meta: "used 11 times" })}
        ${spine({ href: "#history/low-sun", seed: "Glasshouse Weather", who: "Odile Marrow", what: "Glasshouse Weather (2019)", sub: "You chose the edition. 14 tracks.", meta: "14 tracks, FLAC 24 bit" })}`)}`;
  }

  /* ---------- Attic ---------- */
  function attic(sub) {
    if (sub === "empty") return `<div class="page-head"><h1 class="t-page">The attic is empty</h1><p class="lede">Copies that sleeve replaces, second copies and anything you discard are kept here until you delete them. sleeve never deletes audio by itself.</p></div>`;
    const row = (seed, who, what, why, size) => `<tr><td><span style="display:flex;gap:12px;align-items:center"><span style="width:36px">${cover(seed)}</span><span><b style="font-stretch:78%">${who}</b><br>${what}</span></span></td><td class="why">${why}</td><td class="num">${size}</td><td style="white-space:nowrap"><button class="link" data-act="Put back">Put back</button>&emsp;<button class="link" data-dialog="one">Delete</button></td></tr>`;
    const dialog = sub === "clear" ? `<div class="scrim"><div class="dialog" role="alertdialog" aria-labelledby="dt" aria-describedby="dd"><h2 class="t-head" id="dt">Delete all 43 copies for good?</h2><p id="dd">This frees 2.9 GB and it's the one thing sleeve can't undo. Your library isn't touched: every one of these has a better or equal copy on the shelf, except the 2 you discarded yourself.</p><div class="row"><a class="btn" href="#attic">Keep them</a><a class="btn danger primary" href="#attic/empty">Delete 43 copies</a></div></div></div>` : "";
    return `<div class="page-head"><h1 class="t-page">The attic</h1><div class="row"><p class="lede">43 copies that left your library, 2.9 GB. They stay here until you delete them.</p><a class="btn danger" href="#attic/clear">Delete all for good…</a></div></div>
      <div class="matrix-wrap"><table><thead><tr><th scope="col">Copy</th><th scope="col">Why it's here</th><th scope="col">Size</th><th></th></tr></thead><tbody>
      ${row("Low Sun Motel", "The Paper Meridians", "Low Sun Motel, MP3 192 kbit/s", "Replaced today by a FLAC rip of the same album.", "78 MB")}
      ${row("Night Ferry Timetable", "Harbour Static", "29 second copies from the recovered pile", "Same audio as a file that was kept, such as <span class='path'>Slipway (1).mp3</span> next to <span class='path'>Slipway.mp3</span>.", "241 MB")}
      ${row("damaged", "Tolliver Finch", "Borrowed Coat (acoustic).mp3", "Damaged: the file has a 2 MB hole at 1:12. It's on your <a class='link' href='#gaps'>gaps</a> list.", "6 MB")}
      ${row("Understudy", "Kiln & Tide", "Understudy, FLAC with an MP3-like cut-off", "You kept your MP3 instead, on 12 March.", "287 MB")}
      ${row("Signal Fires", "Unknown", "f_00231.mp3", "You discarded it from the inbox on 9 March.", "4 MB")}
      <tr class="fold"><td colspan="4"><button class="link">9 more. Show them</button></td></tr>
      </tbody></table></div>${dialog}`;
  }

  /* ---------- Gaps ---------- */
  function gaps() {
    const slots = (n, missing) => `<span class="slots" role="img" aria-label="${n - missing.length} of ${n} tracks">${Array.from({ length: n }, (_, i) => `<i class="${missing.includes(i + 1) ? "gap" : ""}"></i>`).join("")}</span>`;
    const g = (seed, who, what, n, missing, names, extra = "") => `<li class="gaprow">${cover(seed)}<div><span class="who" style="font-weight:750;font-stretch:75%;font-size:16px">${who}</span><br>${what} <span class="quiet">${missing.length} of ${n} missing</span><br>${slots(n, missing)}<ol>${names.map((x) => `<li>${x}</li>`).join("")}</ol>${extra}</div><button class="link t-small">Hide this album</button></li>`;
    return `<div class="page-head"><h1 class="t-page">Albums with gaps</h1><div class="row"><p class="lede">4 albums on your shelf are missing songs. Drop a missing track in any format and it fills the gap.</p><button class="btn" data-act="Copied the list of">Copy as a shopping list</button></div></div>
      <section><div class="sec-head"><h2 class="t-head">Songs missing</h2></div><ul>
      ${g("Signal Fires", "Tolliver Finch", "Signal Fires (2003)", 12, [5, 11], ["5. Kerosene Hymnal", "11. Last Bus to Marlow"])}
      ${g("Night Ferry Timetable", "Harbour Static", "Night Ferry Timetable (2014)", 12, [6], ["6. Slipway"], `<p class="t-small ask" style="margin-top:4px">A file for this track is waiting in the <a class="link" href="#inbox/pile">inbox</a>.</p>`)}
      ${g("Salt Year b", "Marrow & Vane", "The Quiet Engine (1998)", 14, [1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14], ["You have one track of 14: 5. Understairs"])}
      ${g("damaged", "Tolliver Finch", "Borrowed Coat (acoustic), bonus track of Signal Fires", 1, [1], ["Your file is damaged and sits in the attic."])}
      </ul></section>
      <section><div class="sec-head"><h2 class="t-head">Discs sleeve can't fill</h2></div><p class="quiet" style="padding:12px 0;max-width:66ch">These releases include a DVD or cassette. No songs are missing from their audio CDs, so they're listed once and left alone.</p>
      <ul><li class="spine" style="grid-template-columns:6px minmax(0,1fr) auto">${edge("Glasshouse Weather")}<span><span class="who">Odile Marrow</span><span class="what">Glasshouse Weather (2019)</span></span><span class="meta">disc 2, DVD-Video, 8 tracks</span></li></ul></section>`;
  }

  /* ---------- Shell ---------- */
  const pages = { drop, inbox, history, attic, gaps, rules };
  const states = {
    drop: [["", "busy"], ["empty", "empty"], ["failed", "a failed import"], ["offline", "offline"], ["over", "dragging over"]],
    inbox: [["", "list"], ["editions", "editions"], ["single", "single with rule"], ["pile", "pile, accept many"], ["quality", "quality"], ["empty", "empty"]],
    history: [["", "list"], ["low-sun", "evidence"], ["undone", "undone"], ["empty", "empty"]],
    attic: [["", "list"], ["clear", "confirm delete"], ["empty", "empty"]],
    gaps: [["", "list"]], rules: [["", "list"]],
  };
  const nav = [["drop", "Drop", "2 running"], ["inbox", "Inbox", 4], ["history", "History", ""], ["attic", "Attic", "2.9 GB"], ["gaps", "Gaps", "4"]];
  let last = { text: "Shelved Low Sun Motel", sub: "11:21, replaced an MP3 copy" };

  function render() {
    const [page = "drop", sub = ""] = location.hash.replace(/^#/, "").split("/");
    const p = pages[page] ? page : "drop";
    const cur = p === "rules" ? "inbox" : p;
    const offline = p === "drop" && sub === "offline";
    const links = (cls) => nav.map(([id, label, n]) => `<a href="#${id}" ${id === cur ? 'aria-current="page"' : ""}>${label}${typeof n === "number" ? `<span class="dot" aria-label="${n} waiting">${n}</span>` : `<span class="n">${n}</span>`}</a>`).join("");
    $("#app").innerHTML = `
      <div class="app"><aside class="rail">
        <a class="wordmark" href="#drop"><svg viewBox="0 0 22 22" aria-hidden="true"><rect x="1.5" y="1.5" width="19" height="19" fill="none" stroke="currentColor" stroke-width="3"/><circle cx="11" cy="11" r="3.5" fill="currentColor"/></svg>sleeve</a>
        <nav class="nav" aria-label="Pages">${links()}</nav>
        <div class="rail-foot">
          <div class="last" aria-live="polite"><span class="quiet">Last thing done</span><b>${last.text}</b><span class="quiet">${last.sub}</span> <button class="link" id="undo">Undo <kbd>Z</kbd></button></div>
          <div class="pulse ${offline ? "off" : ""}"><i></i><span>${offline ? "No connection to sleeve" : "Connected. 2 drops running."}</span></div>
          <div class="rail-tools"><button class="link" id="theme">${root.dataset.theme === "dark" ? "Light" : "Dark"}</button><button class="link keyhint" data-dialog="keys">Keys <kbd>?</kbd></button></div>
        </div></aside>
        <div>${offline ? `<div class="banner" role="status"><b>Lost the connection to sleeve.</b><span>The work carries on on the NAS; this page just can't see it. Uploads pause and pick up where they stopped. Trying again in 8 seconds.</span><button class="link">Try now</button></div>` : ""}
        <main id="main" tabindex="-1">${pages[p](sub)}</main></div></div>
      ${last.sub.startsWith("just now") ? `<div class="did" role="status"><span>${last.text}</span><button class="link" data-undo>Undo</button></div>` : ""}
      <nav class="tabbar" aria-label="Pages">${links()}</nav>
      <div class="proto"><span>Prototype state</span><select id="state" aria-label="Prototype state">${states[p].map(([v, l]) => `<option value="${v}" ${v === sub ? "selected" : ""}>${l}</option>`).join("")}</select></div>
      <div id="dialog"></div>`;
    if (p === "drop" && sub === "over") { $("#zone").classList.add("over"); $("#zone-title").textContent = "Let go to drop 14 files"; }
    $("#state").onchange = (e) => { location.hash = `#${p}${e.target.value ? `/${e.target.value}` : ""}`; };
    $("#theme").onclick = () => { setTheme(root.dataset.theme === "dark" ? "light" : "dark"); render(); };
    document.querySelectorAll("input[name=cand],input[name=candm]").forEach((r) => { r.onchange = () => { picked = Number(r.value); render(); }; });
    if (params.get("dialog")) openDialog(params.get("dialog"));
  }
  function openDialog(kind) {
    const body = {
      mb: `<h2 class="t-head" id="dt">Paste a MusicBrainz link</h2><p>A link to the release, or to the recording for a single. sleeve then shows how your files fit it before anything is filed.</p><input class="field" placeholder="https://musicbrainz.org/release/…" aria-label="MusicBrainz link"><div class="row"><button class="btn" data-close>Cancel</button><button class="btn primary" data-close>Compare with my files</button></div>`,
      one: `<h2 class="t-head" id="dt">Delete this copy for good?</h2><p>This can't be undone. Your library isn't touched.</p><div class="row"><button class="btn" data-close>Keep it</button><button class="btn danger primary" data-close>Delete this copy</button></div>`,
      keys: `<h2 class="t-head" id="dt">Keys</h2><dl class="keys">
        <dt><kbd>G</kbd> then <kbd>D</kbd> <kbd>I</kbd> <kbd>H</kbd> <kbd>A</kbd> <kbd>P</kbd></dt><dd>Go to Drop, Inbox, History, Attic, Gaps</dd>
        <dt><kbd>J</kbd> <kbd>K</kbd></dt><dd>Next and previous item</dd><dt><kbd>1</kbd> <kbd>2</kbd> <kbd>3</kbd></dt><dd>Pick a candidate</dd>
        <dt><kbd>↵</kbd></dt><dd>Do the main action</dd><dt><kbd>L</kbd></dt><dd>Paste a MusicBrainz link</dd><dt><kbd>T</kbd></dt><dd>Keep my tags</dd>
        <dt><kbd>X</kbd></dt><dd>Move to the attic</dd><dt><kbd>Space</kbd></dt><dd>Play 20 seconds of the file</dd><dt><kbd>Z</kbd></dt><dd>Undo the last thing done</dd><dt><kbd>O</kbd></dt><dd>Choose files to drop</dd></dl><div class="row"><button class="btn primary" data-close>Close</button></div>`,
    }[kind];
    if (!body) return;
    $("#dialog").innerHTML = `<div class="scrim"><div class="dialog" role="dialog" aria-modal="true" aria-labelledby="dt">${body}</div></div>`;
    const f = $("#dialog .field") || $("#dialog .btn"); if (f) f.focus();
  }
  document.addEventListener("click", (e) => {
    const t = e.target.closest("[data-act],[data-dialog],[data-close],[data-go],[data-undo],#undo,#unfold");
    if (!t) { if (e.target.classList.contains("scrim") && $("#dialog").contains(e.target)) $("#dialog").innerHTML = ""; return; }
    if (t.dataset.dialog) return openDialog(t.dataset.dialog);
    if (t.hasAttribute("data-close")) { $("#dialog").innerHTML = ""; return; }
    if (t.dataset.go) { location.hash = t.dataset.go; return; }
    if (t.id === "undo" || t.hasAttribute("data-undo")) { last = { text: `Undid: ${last.text.replace(/^Undid: /, "")}`, sub: "just now, it's back where it was" }; return render(); }
    if (t.id === "unfold") { t.textContent = "Tracks 2 to 7: Tin Roof Hymn, Causeway, A Map of the Reservoir, Half Light, Brine, Quarry Song. All the same."; return; }
    const [page, sub] = location.hash.replace(/^#/, "").split("/");
    const c = cases.find((x) => x.id === sub);
    last = { text: `${t.dataset.act} ${c ? c.what : "it"}`.trim(), sub: "just now" };
    if (page === "inbox") { const i = cases.findIndex((x) => x.id === sub); location.hash = `#inbox/${cases[(i + 1) % cases.length].id}`; }
    render();
  });
  let g = false;
  document.addEventListener("keydown", (e) => {
    if (e.target.matches("input,select,textarea") || e.metaKey || e.ctrlKey) return;
    const [page, sub] = location.hash.replace(/^#/, "").split("/");
    if (e.key === "Escape") { $("#dialog").innerHTML = ""; return; }
    if (g) { g = false; const to = { d: "drop", i: "inbox", h: "history", a: "attic", p: "gaps" }[e.key]; if (to) location.hash = `#${to}`; return; }
    if (e.key === "g") { g = true; return; }
    if (e.key === "?") return openDialog("keys");
    if (e.key === "z") return $("#undo").click();
    if (page !== "inbox") return;
    const i = cases.findIndex((x) => x.id === sub);
    if (e.key === "j") location.hash = `#inbox/${cases[Math.min(cases.length - 1, i + 1)].id}`;
    if (e.key === "k") location.hash = `#inbox/${cases[Math.max(0, i - 1)].id}`;
    if (sub === "editions" && ["1", "2", "3"].includes(e.key)) { picked = Number(e.key) - 1; render(); }
    if (e.key === "l") openDialog("mb");
    if (e.key === "Enter" && !e.target.closest("button,a")) { const b = $(".decide .primary"); if (b) b.click(); }
  });
  ["dragenter", "dragover"].forEach((n) => document.addEventListener(n, (e) => { e.preventDefault(); const z = $("#zone"); if (z) z.classList.add("over"); }));
  ["dragleave", "drop"].forEach((n) => document.addEventListener(n, (e) => { e.preventDefault(); const z = $("#zone"); if (z && (n === "drop" || !e.relatedTarget)) z.classList.remove("over"); }));
  addEventListener("hashchange", () => { render(); $("#main").focus({ preventScroll: true }); scrollTo(0, 0); });
  render();
})();
