"use strict";

const form = document.querySelector("#login-form");
const password = document.querySelector("#password");
const button = form.querySelector("button");
const error = document.querySelector("#login-error");

form.addEventListener("submit", async ev => {
  ev.preventDefault();
  if (button.disabled) return;
  button.disabled = true;
  error.textContent = "";
  try {
    const response = await fetch("/api/login", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Crucible": "1" },
      body: JSON.stringify({ password: password.value }),
    });
    if (response.ok) {
      password.value = "";
      location.replace("/");
      return;
    }
    if (response.status === 401) {
      // Protection may have been removed since this page was opened.
      const auth = await fetch("/api/auth").then(r => r.json());
      if (auth.signed_in) { location.replace("/"); return; }
      error.textContent = "Incorrect password. Try again.";
      password.select();
    } else {
      error.textContent = "Couldn’t sign in. Try again.";
    }
  } catch {
    error.textContent = "Couldn’t reach Crucible. Check your connection.";
  } finally {
    button.disabled = false;
  }
});
