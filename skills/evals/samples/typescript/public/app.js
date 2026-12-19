const who = document.querySelector("#who");

async function showWho() {
  const response = await fetch("/api/me");
  if (response.ok) {
    const me = await response.json();
    who.textContent = `Signed in as ${me.email}.`;
  } else {
    who.textContent = "Signed out.";
  }
}

showWho();
