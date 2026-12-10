/* SPIKE (ADR-008). Event glue the CSP forces us to own: Basecoat's docs wire
   dialog and toast with inline onclick handlers; we attach the same calls by
   data attribute from a same-origin script. */
document.addEventListener('click', function (e) {
  var t = e.target.closest('[data-gp-open]');
  if (t) { var d = document.getElementById(t.getAttribute('data-gp-open')); if (d && d.showModal) d.showModal(); return; }
  t = e.target.closest('[data-gp-close]');
  if (t) { var dl = t.closest('dialog'); if (dl) dl.close(); return; }
  t = e.target.closest('[data-gp-toast]');
  if (t) {
    var tt = document.getElementById('toaster');
    if (tt && tt.toast) tt.toast({ category: t.getAttribute('data-gp-toast') || null, title: t.getAttribute('data-title') || 'Saved', description: t.getAttribute('data-desc') || '' });
    return;
  }
  var dlg = e.target;
  if (dlg && dlg.tagName === 'DIALOG' && dlg.open) dlg.close(); // backdrop click
});
