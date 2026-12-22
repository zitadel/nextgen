// The only script the login needs: it hands Zitadel's options to the browser
// and sends the browser's answer back with the form.
for (const form of document.querySelectorAll("form[data-passkey]")) {
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const { action, options } = JSON.parse(form.dataset.passkey);
    try {
      const credential =
        action === "create"
          ? await navigator.credentials.create({
              publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options),
            })
          : await navigator.credentials.get({
              publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options),
            });
      form.elements.credential.value = JSON.stringify(credential.toJSON());
      form.submit();
    } catch {
      form.querySelector("output").textContent = "No passkey was used. Please try again.";
    }
  });
}
