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

// Share-location: the browser's geolocation prompt is the consent
// gate. Coordinates are POSTed only after an explicit grant, with
// the owner + CSRF tokens; a denial sends nothing.
document.addEventListener("DOMContentLoaded", function () {
  var button = document.getElementById("share-location");
  if (!button) { return; }
  var status = document.getElementById("location-status");
  button.addEventListener("click", function () {
    if (!navigator.geolocation) {
      status.textContent = "This browser has no geolocation — name a place in chat instead.";
      return;
    }
    status.textContent = "Waiting for browser permission…";
    navigator.geolocation.getCurrentPosition(function (pos) {
      var body = new URLSearchParams({
        csrf_token: document.getElementById("location-csrf").value,
        owner_token: document.getElementById("location-owner-token").value,
        lat: String(pos.coords.latitude),
        lon: String(pos.coords.longitude)
      });
      fetch("/location", { method: "POST", body: body }).then(function (resp) {
        status.textContent = resp.ok
          ? "Location shared for 30 minutes. Ask Orion for nearby places."
          : "Refused (" + resp.status + ") — check the owner token.";
      }).catch(function () {
        status.textContent = "Could not reach Orion — nothing was shared.";
      });
    }, function () {
      status.textContent = "Permission denied — nothing shared. Name a place in chat instead.";
    }, { timeout: 15000, maximumAge: 0 });
  });
});
