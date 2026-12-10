// Login page: show/hide password toggle. External file so the page needs no
// inline script under the panel CSP (script-src 'self'). The labels come from
// the button's data-label-show / data-label-hide attributes (server-translated).
(function () {
  var btn = document.getElementById('pw-toggle');
  if (!btn) { return; }
  var inp = document.getElementById('password');
  var eye = btn.querySelector('.pw-eye');
  var off = btn.querySelector('.pw-eye-off');
  btn.addEventListener('click', function () {
    var show = inp.type === 'password';
    inp.type = show ? 'text' : 'password';
    btn.setAttribute('aria-pressed', show ? 'true' : 'false');
    btn.setAttribute('aria-label', btn.getAttribute(show ? 'data-label-hide' : 'data-label-show'));
    if (eye) { eye.hidden = show; }
    if (off) { off.hidden = !show; }
  });
})();
