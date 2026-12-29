const $ = (id) => document.getElementById(id),
  num = (n) => n.toLocaleString("en-US");
const icons = {
  grid: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
  ticket: "M2 5h20v5a2 2 0 0 0 0 4v5H2v-5a2 2 0 0 0 0-4zM15 5v3m0 3v2m0 3v3",
  clock: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2",
  users:
    "M15 20v-2a6 5 0 0 0-12 0v2M12.5 7.5a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0M16 4q6 3.5 0 7m2 3q4 1 4 6",
  history: "M3 10a9 9 0 1 1 2 8M3 4v6h6M12 7v5l4 2",
  arrow: "M4 12h16m-7-7 7 7-7 7",
};
const icon = (n) =>
  `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[n]}"/></svg>`;
document
  .querySelectorAll("[data-icon]")
  .forEach((i) => (i.outerHTML = icon(i.dataset.icon)));
const coin = '<i class="coin"></i>',
  table = (id) => state.tables.find((t) => t.ID === id),
  bets = (t) => t.Bets || [],
  mine = (t) => bets(t).find((b) => b.Player === state.me.Name);
let state,
  page,
  busy = false,
  pending = false,
  timer,
  offline = false;
function notify(message) {
  clearTimeout(timer);
  $("toast").hidden = false;
  $("toast").textContent = message;
  timer = setTimeout(() => ($("toast").hidden = true), 4100);
}
function update(id, html) {
  let el = $(id);
  if (el.dataset.value !== String(html)) {
    el.innerHTML = html;
    el.dataset.value = html;
  }
}
async function sync(action, body) {
  if (accountRequired && !profile) return;
  if (!action && (busy || pending)) return;
  if (action && pending) return;
  if (action) pending = true;
  else busy = true;
  try {
    const res = await fetch(
      action
        ? action === "bet"
          ? "/api/v1/bets"
          : "/api/v1/wallet/top-ups"
        : "/api/v1/board-state",
      action
        ? {
            method: "POST",
            headers: {
              "Content-Type": "application/json",
              "Idempotency-Key": idempotencyKey(),
            },
            body: JSON.stringify(body),
          }
        : { signal: AbortSignal.timeout(4500) },
    );
    if (res.status === 401) {
      if (accountRequired) return showAccess(false, "Your session expired. Sign in again.");
      await postJSON("/api/v1/sessions/guest", {});
      notify("Session expired. Reconnecting…");
      return;
    }
    const next = await res.json();
    if (!res.ok) {
      if (res.status < 500) {
        const message = next?.error?.message || "Command rejected.";
        if ($("modal").open) $("modal").close();
        notify(message);
        return;
      }
      throw new Error(`Request failed with HTTP ${res.status}`);
    }
    if (!action && pending) return;
    if (action === "add" && !next.error) {
      $("modal").close();
      notify(`${num(body.Amount)} credits added`);
    }
    if (state && next.now < state.now) return;
    if (state?.me.Name === next.me.Name) {
      const latest = next.me.History?.[0];
      if (latest && latest.Round !== state.me.History?.[0]?.Round)
        notify(
          `${table(latest.Game).Name}: ${latest.Result} — ${profit(latest)}`,
        );
    }
    offline = false;
    state = next;
    render();
  } catch (e) {
    offline = true;
    notify(
      "Connection interrupted. Check your balance and bets before retrying.",
    );
    console.error(e);
  } finally {
    if (action) pending = false;
    else busy = false;
  }
}
function idempotencyKey() {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID();
  return `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}
const profit = (b) =>
  b.Paid === b.Amount
    ? "Push"
    : (b.Paid > b.Amount ? "+" : "") + num(b.Paid - b.Amount) + " credits";
const clock = (t) => `${Math.max(0, Math.ceil((t.End - state.now) / 1000))}s`;
const online = '<span class="online" id="online"></span>';
function lobby() {
  return `<div class="row title"><h1>Game lobby <svg width="45" viewBox="0 0 42 38"><path fill="#ffcd36" stroke="currentColor" stroke-width="2" d="M13 8l4 10 9 4-9 3-4 11-4-11-8-3 8-4zM31 1l2 6 6 2-6 2-2 7-2-7-6-2 6-2z"/></svg></h1>${online}</div>
 <div class="cards">${state.tables.map((t) => `<article><a class="art" href="#${t.ID}"><img alt="${t.Name}" src="${t.ID}.png"><span class="live">LIVE</span></a><div class="body"><div class="row"><h2>${t.Name}</h2><span class="counter" id="${t.ID}time"></span></div><div class="meta">${coin}${num(t.Min)} – ${num(t.Max)}<span></span>${icon("users")}<b id="${t.ID}count"></b></div><a class="primary" href="#${t.ID}">Play now ${icon("arrow")}</a></div></article>`).join("")}</div>
 <div class="row recent"><h2>${icon("history")}Recent rounds</h2><select id="filter" aria-label="Filter rounds"><option value="">All games</option>${state.tables.map((t) => `<option value="${t.ID}">${t.Name}</option>`).join("")}</select></div><section class="panel" id="history"></section>`;
}
function history() {
  const rows = state.tables
    .flatMap((t) => t.Recent || [])
    .filter((r) => !$("filter").value || r.Game === $("filter").value)
    .sort((a, b) => b.Time - a.Time)
    .slice(0, 8);
  update(
    "history",
    rows.length
      ? `<table><thead><tr><th>Game</th><th>Result</th><th>Players</th><th>Total bet</th><th>Time</th></tr></thead><tbody>${rows.map((r) => `<tr><td>${gameLink(r)}</td><td>${r.Result}</td><td>${r.Players}</td><td>${num(r.Total)}</td><td>${new Date(r.Time).toLocaleTimeString("en-GB")}</td></tr>`).join("")}</tbody></table>`
      : "<p>Waiting for the first round to finish…</p>",
  );
}
function gameLink(r) {
  return `<a class="mini" href="#${r.Game}"><img src="${r.Game}.png" alt="">${table(r.Game).Name}</a>`;
}
function personal() {
  let rows = state.tables
    .map(mine)
    .filter(Boolean)
    .concat(state.me.History || []);
  update(
    "personal",
    rows.length
      ? rows
          .map(
            (b) =>
              `<div class="row entry">${gameLink(b)}<span>${b.Pick} · ${num(b.Amount)}<small>${b.Result || "Round in progress"}</small></span><b>${b.Result ? profit(b) : "Pending"}</b></div>`,
          )
          .join("")
      : '<p>No bets yet. <a href="#">Visit the lobby →</a></p>',
  );
}
function room(t) {
  return `<a href="#">← Game lobby</a><div class="row title"><h1>${t.Name}</h1>${online}</div><div class="room"><article><div class="art"><img src="${t.ID}.png" alt=""><span class="live">LIVE</span></div><div class="body"><h2 id="result"></h2><p>${t.Rules}</p></div></article>
 <article class="body"><div class="row"><h2>Place a bet</h2><span class="counter" id="time"></span></div><p id="round"></p><form id="wager"><label>Bet on<select id="pick">${t.Picks.map((p) => `<option>${p}</option>`).join("")}</select></label><label>Stake (${num(t.Min)} – ${num(t.Max)})<input type="number" id="stake" required min="${t.Min}" max="${t.Max}" value="${t.Min}"></label><button class="primary" id="place">Place bet</button></form><p id="status"></p></article></div><h2 class="recent">Current bets</h2><section class="panel" id="players"></section>`;
}
function tiles(id, result) {
  let faces = [];
  if (id === "slots") {
    const symbols = {
      Cherry: "🍒",
      Lemon: "🍋",
      Bell: "🔔",
      Bar: "BAR",
      Seven: "7",
      Diamond: "💎",
    };
    faces = result.split(" · ").map((s) => symbols[s]);
  } else if (id === "dice") {
    faces = result
      .split(" = ")[0]
      .split(" + ")
      .map((n) => String.fromCodePoint(0x267f + Number(n)));
  } else if (id === "roulette") faces = [result.split(" ")[0]];
  return faces
    .map(
      (face) =>
        `<span aria-hidden="true" class="face ${id} ${result.split(" ")[1]}">${face}</span>`,
    )
    .join("");
}
function refreshRoom(t) {
  const bet = mine(t),
    last = t.Recent?.[0],
    previous = state.me.History?.find((b) => b.Game === t.ID);
  update(
    "result",
    last
      ? `<small>Last result · #${last.Round}</small>${tiles(t.ID, last.Result)}<div>${last.Result}</div>`
      : "First round in progress",
  );
  update("time", icon("clock") + clock(t));
  update("round", `Round #${t.Round} · ${(t.Players ?? bets(t).length)} playing`);
  $("place").disabled = !!bet || offline;
  $("stake").disabled = $("pick").disabled = !!bet;
  update(
    "place",
    bet ? `Bet placed · ${num(bet.Amount)} on ${bet.Pick}` : "Place bet",
  );
  update(
    "status",
    previous
      ? `Your last bet: ${previous.Result} · ${profit(previous)}`
      : "One bet per player per round.",
  );
  update(
    "players",
    bets(t)
      .map(
        (b) =>
          `<div class="row entry"><b>${b.Player === state.me.Name ? "You" : b.Player}</b>${b.Pick}<b>${num(b.Amount)} credits</b></div>`,
      )
      .join("") || "<p>No bets yet this round.</p>",
  );
}
function render() {
  if (!state) return;
  const id = location.hash.slice(1),
    t = table(id),
    personalPage = id === "bets";
  update("balance", num(state.me.Balance));
  if (page !== id) {
    page = id;
    $("home").className = personalPage ? "" : "active";
    $("bets").className = personalPage ? "active" : "";
    $("main").innerHTML = t
      ? room(t)
      : personalPage
        ? `<div class="row title"><h1>My bets</h1>${online}</div><section class="panel" id="personal"></section>`
        : lobby();
    window.scrollTo(0, 0);
    if (t)
      $("wager").onsubmit = (e) => {
        e.preventDefault();
        sync("bet", {
          Game: id,
          Round: table(id).Round,
          Pick: $("pick").value,
          Amount: +$("stake").value,
        });
      };
    else if (!personalPage) $("filter").onchange = renderHistory;
  }
  update("online", `${state.online} online`);
  if (t) return refreshRoom(t);
  if (personalPage) return personal();
  for (const t of state.tables) {
    update(t.ID + "time", icon("clock") + clock(t));
    update(t.ID + "count", (t.Players ?? bets(t).length) + " playing");
  }
  renderHistory();
}
$("wallet").onclick = () => {
  if (!state) return;
  $("content").innerHTML =
    `<h2>Add credits</h2><p>Demo wallet · No real payment</p><form id="add"><label>Play credits (1 – 10,000)<input id="amount" type="number" min="1" max="10000" required value="1000"></label><button class="primary">Confirm top-up</button></form>`;
  $("add").onsubmit = (e) => {
    e.preventDefault();
    sync("add", { Amount: +$("amount").value });
  };
  $("modal").showModal();
};
$("avatar").onclick = showProfile;
$("close").onclick = () => $("modal").close();
window.onhashchange = render;
startBoard();
