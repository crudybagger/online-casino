let accountRequired = false, profile, polling;

async function postJSON(path, body, headers = {}) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json", ...headers },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(14000),
  });
  const result = await res.json();
  if (!res.ok) throw new Error(result.error?.message || "Please try again.");
  return result;
}

async function startBoard() {
  try {
    const mode = await fetch("/api/v1/mode");
    if (!mode.ok) throw new Error();
    accountRequired = (await mode.json()).accounts;
    if (accountRequired) {
      const me = await fetch("/api/v1/me");
      if (me.status === 401) return showAccess(true);
      if (!me.ok) throw new Error();
      profile = await me.json();
    }
    document.body.className = "";
    await sync();
    if (accountRequired && !profile) return;
    polling = setInterval(() => sync(), 1000);
    const result = new URLSearchParams(location.search).get("checkout");
    if (["success", "cancel"].includes(result) && profile) {
      window.history.replaceState(null, "", location.pathname + location.hash);
      showProfile(result);
    }
  } catch {
    $("main").textContent = "Unable to connect. Refresh the page to retry.";
  }
}

function showAccess(register, message = "") {
  clearInterval(polling);
  state = page = profile = undefined;
  $("modal").close();
  $("content").replaceChildren();
  $("main").replaceChildren();
  document.body.className = "connecting";
  $("main").hidden = true;
  $("welcome").hidden = false;
  const form = $("access-form");
  form.reset();
  $("form-title").textContent = $("continue").textContent =
    register ? "Create account" : "Sign in";
  form.elements.password.autocomplete = register ? "new-password" : "current-password";
  $("consent").disabled = $("consent").hidden = !register;
  $("switch-mode").textContent = register
    ? "Already registered? Sign in" : "New here? Create account";
  $("switch-mode").onclick = () => showAccess(!register);
  $("form-error").textContent = message;
  form.onsubmit = async (e) => {
    e.preventDefault();
    $("continue").disabled = $("switch-mode").disabled = true;
    const data = Object.fromEntries(new FormData(form));
    if (register) {
      data.adult = form.elements.adult.checked;
      data.terms = form.elements.terms.checked;
    }
    try {
      await postJSON(register ? "/api/v1/accounts" : "/api/v1/login", data);
      location.reload();
    } catch (error) {
      $("form-error").textContent = error.message;
      $("continue").disabled = $("switch-mode").disabled = false;
    }
  };
}

function showProfile(result) {
  if (!state && !profile) return;
  $("content").innerHTML = `<h2 id="identity"></h2>
    <p id="account-detail"></p><a class="primary" href="#bets" id="my-bets">My bets</a>
    <section id="report"></section><p id="profile-error" role="alert"></p>`;
  $("identity").textContent = state?.me.Name || "My account";
  $("account-detail").textContent = profile?.email || "Guest session · Free play credits";
  $("my-bets").onclick = () => $("modal").close();
  $("modal").showModal();
  if (!profile) return;
  const logout = document.createElement("button");
  logout.className = "link";
  logout.textContent = "Sign out";
  logout.onclick = async () => {
    try {
      await postJSON("/api/v1/logout", {});
      location.replace("/");
    } catch (e) {
      $("profile-error").textContent = e.message;
    }
  };
  $("content").append(logout);
  loadReport($("report"), result);
}

async function loadReport(panel, result) {
  try {
    const response = await fetch("/api/v1/purchase");
    if (!response.ok) throw new Error("Report status unavailable.");
    const purchase = await response.json();
    if (!purchase.enabled && !purchase.paid) return;
    panel.innerHTML = `<h3>Simulation report</h3>
      <p>CSV · 600,000 fair rounds across three games. This report has no effect on play credits.</p>`;
    if (purchase.paid) {
      panel.insertAdjacentHTML("beforeend", '<a class="primary" href="/api/v1/report.csv" download>Download report</a>');
      return;
    }
    if (result === "success") {
      panel.insertAdjacentHTML("beforeend", '<p>Awaiting confirmation from Stripe.</p><button class="link">Check again</button>');
      panel.querySelector("button").onclick = () => loadReport(panel, result);
      return;
    }
    if (result === "cancel") panel.insertAdjacentHTML("beforeend", "<p>Checkout cancelled.</p>");
    const price = new Intl.NumberFormat("en-US", {
      style: "currency", currency: purchase.currency,
    }).format(purchase.amount / 100);
    const checkout = document.createElement("button");
    checkout.className = "primary";
    checkout.textContent = purchase.live
      ? `Buy CSV with Stripe · ${price}`
      : `Stripe test checkout · ${price}`;
    const key = idempotencyKey();
    checkout.onclick = async () => {
      checkout.disabled = true;
      try {
        const { url } = await postJSON("/api/v1/checkout", {}, { "Idempotency-Key": key });
        if (new URL(url).origin !== "https://checkout.stripe.com") throw new Error("Invalid checkout link.");
        location.assign(url);
      } catch (error) {
        $("profile-error").textContent = error.message;
        checkout.disabled = false;
      }
    };
    panel.append(checkout);
  } catch (error) {
    panel.textContent = error.message;
  }
}
