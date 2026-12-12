// Confirm before the one mutating action; the server still
// requires the owner token + CSRF token regardless.
document.addEventListener("DOMContentLoaded", function () {
  var form = document.getElementById("restart-form");
  if (form) {
    form.addEventListener("submit", function (event) {
      if (!window.confirm("Restart the Orion daemon now?")) {
        event.preventDefault();
      }
    });
  }
});
