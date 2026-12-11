// The form glue for the sign-up gate. signup-pow-standalone.mjs comes before
// this file in the same module, so zitadelSolveSignupPow is already on the
// window — the reverse of passkey.js, where the glue has to listen first.
//
// The puzzle is answered here, in the visitor's browser, because that is the
// cost the gate exists to impose. Solving it on the server would spend the
// app's CPU on every attempt instead.
const gate = document.querySelector("[data-signup-pow]");
if (gate) {
  const form = gate.closest("form");
  const proof = form.elements[gate.dataset.signupPowField];
  const solving = window
    .zitadelSolveSignupPow(JSON.parse(gate.dataset.signupPow))
    .then((answer) => {
      proof.value = answer;
    })
    .catch(() => {
      // The server refuses an unanswered submission and re-renders the step
      // with a fresh puzzle, which is the retry.
    });

  // Submitting before it is answered would only be refused, so the first
  // submit waits for it rather than making the visitor try again. The button
  // that was pressed is handed back to the re-submit: it carries the action
  // the step is being asked for, and a bare requestSubmit() would drop it.
  form.addEventListener("submit", (event) => {
    if (proof.value) return;
    event.preventDefault();
    const submitter = event.submitter;
    solving.then(() => form.requestSubmit(submitter));
  });
}
