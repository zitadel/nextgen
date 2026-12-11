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
  // Whether the solver has finished, however it finished. A puzzle that could
  // not be answered must not hold the form shut: the submission goes without
  // a proof, the server refuses it and answers the step with a fresh puzzle,
  // and that is the retry.
  let settled = false;
  const solving = window
    .zitadelSolveSignupPow(JSON.parse(gate.dataset.signupPow))
    .then((answer) => {
      proof.value = answer;
    })
    .catch(() => {})
    .finally(() => {
      settled = true;
    });

  // Submitting before it is answered would only be refused, so the first
  // submit waits for it rather than making the visitor try again. The button
  // that was pressed is handed to the re-submit: it carries the action the
  // step is being asked for, and a bare requestSubmit() would drop it.
  form.addEventListener("submit", (event) => {
    if (settled || proof.value) return;
    // Back and navigate send none of the step's fields, so they create no
    // user and need no answer; waiting would only make them feel broken.
    if (event.submitter?.dataset.skipsGate !== undefined) return;
    event.preventDefault();
    const submitter = event.submitter;
    solving.then(() => form.requestSubmit(submitter));
  });
}
