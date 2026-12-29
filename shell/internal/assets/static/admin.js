(function(){
  // A sort or page click can beat the filter swap. Keep the link's sort
  // and page, but read editable keys from the same form as a chip change.
  document.addEventListener('htmx:configRequest',function(e){
    var req=e.detail;
    if(!req.elt.matches('a.crm-th-sort, a.page-link') || !req.target) return;
    var form=req.target.querySelector('form.filter-bar');
    if(!form) return;
    var url=new URL(req.path,document.baseURI);
    var live=new FormData(form);
    var keys=new Set();
    form.querySelectorAll('.filter-group input').forEach(function(input){
      keys.add(input.name);
    });
    keys.forEach(function(key){
      url.searchParams.delete(key);
      live.getAll(key).forEach(function(value){url.searchParams.append(key,value);});
    });
    req.path=url.pathname+url.search;
  });

  // Sidebar toggle — persists to a server-readable cookie (sb-c) so the
  // server can SSR the collapsed class directly, killing the FOUC.
  // The server already applies the collapsed class; JS only handles toggling.
  var sb=document.getElementById('sidebar');
  var toggle=document.getElementById('sidebar-toggle');
  function readSbc(){return (document.cookie.match(/(?:^|;\s*)sb-c=([^;]*)/)||[])[1];}
  // Safety net: if SSR missed the class (e.g. cached page), apply client-side.
  if(sb && readSbc()==='1') sb.classList.add('collapsed');
  if(toggle) toggle.addEventListener('click',function(e){
    e.preventDefault();
    sb.classList.toggle('collapsed');
    var v=sb.classList.contains('collapsed')?'1':'0';
    document.cookie='sb-c='+v+';path=/;max-age=604800;samesite=Lax';
  });

  // Sidebar nav active state
  document.querySelectorAll('.sidebar-item').forEach(function(a){
    a.addEventListener('click',function(){
      document.querySelectorAll('.sidebar-item').forEach(function(el){el.classList.remove('active')});
      this.classList.add('active');
    });
  });

  // Entity detail toggle: click again to close (safe: replaceChildren clears DOM)
  document.addEventListener('click',function(e){
    var link=e.target.closest('a[hx-get*="/related"]');
    if(!link) return;
    var targetId=link.getAttribute('hx-target');
    if(!targetId) return;
    var target=document.querySelector(targetId);
    if(target && target.childNodes.length>0){
      e.preventDefault();
      e.stopPropagation();
      target.replaceChildren();
      return false;
    }
  },true);

  // Re-bind after HTMX swaps
  document.addEventListener('htmx:afterSwap',function(){
    document.querySelectorAll('.sidebar-item').forEach(function(a){
      a.addEventListener('click',function(){
        document.querySelectorAll('.sidebar-item').forEach(function(el){el.classList.remove('active')});
        this.classList.add('active');
      });
    });
  });

  // gdNormalizePaste — turn single-newline paragraphs into double-newline so
  // LinkedIn / Twitter / Gmail compose surfaces keep them as separate
  // paragraphs (they collapse `\n` to a space and only honour `\n\n` as a
  // paragraph break). Idempotent: if the text already has `\n\n`, returns
  // unchanged. Bullet groups (lines starting with `-`, `*`, `>`, `•`, `1.`,
  // `1)`, or `#` headers) stay tight: consecutive structural lines joined
  // by single `\n`, so social/email surfaces render them as one list.
  function gdNormalizePaste(text){
    if(!text) return text;
    if(text.indexOf('\n\n')>=0) return text;
    var lines=text.split('\n');
    var STRUCT=/^\s*([-*>•]\s|\d+[.)]\s|#{1,6}\s)/;
    var out='';
    for(var i=0;i<lines.length;i++){
      var line=lines[i];
      if(i===0){out+=line;continue;}
      if(line===''){out+='\n';continue;}
      var thisStruct=STRUCT.test(line);
      var prevStruct=STRUCT.test(lines[i-1]);
      out+=(thisStruct&&prevStruct?'\n':'\n\n')+line;
    }
    return out;
  }

  // Copy-button click delegation — CSP-compliant replacement for inline
  // onclick="gdCopy(...)" in grant_detail.html (page CSP is
  // `script-src 'self' 'unsafe-eval'` with no 'unsafe-inline', so inline
  // handlers and inline <script> are blocked). Button must carry
  // data-copy-pre="<pre id>" + data-copy-field="<n>".
  document.addEventListener('click',function(e){
    var btn=e.target.closest('.gd-copy-btn');
    if(!btn) return;
    var preId=btn.getAttribute('data-copy-pre');
    var fieldNum=btn.getAttribute('data-copy-field')||'';
    var pre=preId?document.getElementById(preId):null;
    if(!pre) return;
    var text=gdNormalizePaste(pre.textContent);
    function flash(label){
      btn.textContent=label;
      btn.classList.add('copied');
      var fb=document.getElementById('copy-feedback');
      if(fb){fb.textContent='Field '+fieldNum+' copied';}
      setTimeout(function(){btn.textContent='Copy';btn.classList.remove('copied');},1500);
    }
    if(navigator.clipboard && navigator.clipboard.writeText){
      navigator.clipboard.writeText(text).then(function(){flash('✓ Copied');}).catch(function(){
        var sel=window.getSelection();var range=document.createRange();
        range.selectNodeContents(pre);sel.removeAllRanges();sel.addRange(range);
      });
    }else{
      var sel=window.getSelection();var range=document.createRange();
      range.selectNodeContents(pre);sel.removeAllRanges();sel.addRange(range);
    }
  });

  // components.CopyButton. The value is selected only when the page may not copy it, so
  // that the focus stays on the button otherwise.
  document.addEventListener('click',function(e){
    var btn=e.target.closest&&e.target.closest('[data-gp-copy]');
    var field=btn&&document.getElementById(btn.getAttribute('data-gp-copy'));
    if(!field) return;
    var said=btn.nextElementSibling, can=navigator.clipboard;
    said.textContent='';
    (can?can.writeText(field.value):Promise.reject()).then(function(){
      said.textContent=said.dataset.copied;
    },function(){
      field.focus(); field.select(); said.textContent=said.dataset.selected;
    });
  });

  // Stage select delegation — CSP-compliant replacement for inline
  // onchange="fetch(...)" on the grant-detail Stage dropdown. Select must
  // carry data-grant-stage-id="<id>".
  document.addEventListener('change',function(e){
    var sel=e.target;
    if(!sel || !sel.matches || !sel.matches('select[data-grant-stage-id]')) return;
    var id=sel.getAttribute('data-grant-stage-id');
    if(!id) return;
    fetch('/admin/grants/'+encodeURIComponent(id)+'/stage',{
      method:'PUT',
      headers:{'Content-Type':'application/x-www-form-urlencoded'},
      body:'stage='+encodeURIComponent(sel.value),
    });
  });
})();

;(function(){
  // ---------------------------------------------------------------------------
  // gd-sortable — delegated drag-and-drop + keyboard reorder for lists marked
  // with class="gd-sortable". ADDITIVE ONLY: all listeners early-return when
  // e.target.closest('.gd-sortable-item') is null, so pages without the markup
  // are completely unaffected. Activates only on:
  //   <ul class="gd-sortable" data-reorder-url="..." data-csrf="...">
  //     <li class="gd-sortable-item" data-id="...">...</li>
  //   </ul>
  //
  // JS adds draggable="true" and tabindex so non-JS clients never see a broken
  // affordance (progressive enhancement).
  // ---------------------------------------------------------------------------

  // -- helpers ----------------------------------------------------------------

  // Post the current DOM order of items to the container's reorder endpoint.
  // Body: csrf_token=<token>&id=<id1>&id=<id2>... (repeated id fields, in order).
  function gdPostOrder(container){
    var url=container.getAttribute('data-reorder-url');
    var csrf=container.getAttribute('data-csrf');
    if(!url||!csrf) return;
    var items=container.querySelectorAll('.gd-sortable-item');
    var parts=['csrf_token='+encodeURIComponent(csrf)];
    for(var i=0;i<items.length;i++){
      var id=items[i].getAttribute('data-id');
      if(id) parts.push('id='+encodeURIComponent(id));
    }
    fetch(url,{
      method:'POST',
      headers:{'Content-Type':'application/x-www-form-urlencoded'},
      body:parts.join('&'),
      credentials:'same-origin'
    }).catch(function(err){
      if(typeof console!=='undefined'&&console.error) console.error('gd-sortable reorder failed',err);
    });
  }

  // Add draggable + tabindex + aria on every .gd-sortable-item in every
  // .gd-sortable container. Idempotent: re-running on already-init'd items is
  // safe (setAttribute/tabIndex are no-ops when value unchanged).
  function gdSortableInit(){
    var containers=document.querySelectorAll('.gd-sortable');
    if(!containers.length) return;
    for(var c=0;c<containers.length;c++){
      var items=containers[c].querySelectorAll('.gd-sortable-item');
      for(var i=0;i<items.length;i++){
        items[i].setAttribute('draggable','true');
        if(!items[i].getAttribute('tabindex')) items[i].setAttribute('tabindex','0');
        items[i].style.cursor='grab';
        items[i].setAttribute('aria-roledescription','sortable item');
      }
    }
  }

  // -- drag state -------------------------------------------------------------

  var gdDragSrc=null; // the item currently being dragged

  // -- delegated listeners ----------------------------------------------------

  // dragstart — record the source item
  document.addEventListener('dragstart',function(e){
    var item=e.target.closest('.gd-sortable-item');
    if(!item) return;
    gdDragSrc=item;
    e.dataTransfer.effectAllowed='move';
  });

  // dragover — reorder live in the DOM as cursor moves; only within same container
  document.addEventListener('dragover',function(e){
    var item=e.target.closest('.gd-sortable-item');
    if(!item||!gdDragSrc||item===gdDragSrc) return;
    // must be in the same .gd-sortable container
    var container=item.closest('.gd-sortable');
    if(!container||!container.contains(gdDragSrc)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect='move';
    // insert before or after based on cursor Y vs item midpoint
    var rect=item.getBoundingClientRect();
    var midY=rect.top+rect.height/2;
    if(e.clientY<midY){
      container.insertBefore(gdDragSrc,item);
    }else{
      var next=item.nextElementSibling;
      if(next) container.insertBefore(gdDragSrc,next);
      else container.appendChild(gdDragSrc);
    }
  });

  // drop — prevent default browser behaviour (e.g. link navigation)
  document.addEventListener('drop',function(e){
    var item=e.target.closest('.gd-sortable-item');
    if(!item&&!gdDragSrc) return;
    e.preventDefault();
    // order already updated live in dragover; just POST
    var container=(gdDragSrc||item).closest('.gd-sortable');
    if(container) gdPostOrder(container);
    gdDragSrc=null;
  });

  // dragend — fallback cleanup (fires even if drop outside, handles reset)
  document.addEventListener('dragend',function(e){
    var item=e.target.closest('.gd-sortable-item');
    if(!item&&!gdDragSrc) return;
    gdDragSrc=null;
  });

  // keydown — Alt+ArrowUp / Alt+ArrowDown for keyboard reorder
  document.addEventListener('keydown',function(e){
    if(!e.altKey) return;
    if(e.key!=='ArrowUp'&&e.key!=='ArrowDown') return;
    var item=document.activeElement&&document.activeElement.closest
      ? document.activeElement.closest('.gd-sortable-item')
      : null;
    if(!item) return;
    var container=item.closest('.gd-sortable');
    if(!container) return;
    e.preventDefault();
    if(e.key==='ArrowUp'){
      var prev=item.previousElementSibling;
      if(prev&&prev.classList.contains('gd-sortable-item')){
        container.insertBefore(item,prev);
        item.focus();
        gdPostOrder(container);
      }
    }else{
      var next=item.nextElementSibling;
      if(next&&next.classList.contains('gd-sortable-item')){
        var afterNext=next.nextElementSibling;
        if(afterNext) container.insertBefore(item,afterNext);
        else container.appendChild(item);
        item.focus();
        gdPostOrder(container);
      }
    }
  });

  // init on load + re-init after HTMX swaps (mirrors sidebar re-bind at ~:43)
  gdSortableInit();
  document.addEventListener('htmx:afterSwap',gdSortableInit);
})();

;(function(){
  // ---------------------------------------------------------------------------
  // sidebar-group-label collapse — delegated click toggle for collapsible nav
  // groups. Persists the collapsed set in cookie sb-g (URL-encoded, comma-
  // separated group names, collapsed-only to keep the value small).
  // ADDITIVE ONLY: early-returns when e.target is not a .sidebar-group-label
  // button, so pages without the group markup are completely unaffected.
  // Re-init on htmx:afterSwap applies the current cookie state to new content.
  // ---------------------------------------------------------------------------

  var GRP_COOKIE='sb-g';

  // Read the sb-g cookie and return a Set of collapsed group names.
  // Format: comma-delimited list; commas are the delimiter so group names
  // must not contain literal commas (developer-defined labels; enforced by convention).
  function readGroups(){
    var m=document.cookie.match(/(?:^|;\s*)sb-g=([^;]*)/);
    if(!m||!m[1]) return new Set();
    var raw;
    try{raw=decodeURIComponent(m[1]);}catch(ex){raw=m[1];}
    return new Set(raw.split(',').map(function(s){return s.trim();}).filter(Boolean));
  }

  // Persist the Set back to sb-g (URL-encoded whole value, 7-day, SameSite=Lax).
  // Group names must not contain literal commas — a comma would be encoded in the
  // value but decoded as a delimiter when read back. Server-side (resource/render.go
  // chromeStateFrom) applies the same decode-then-split logic.
  function writeGroups(set){
    var val=encodeURIComponent(Array.from(set).join(','));
    document.cookie=GRP_COOKIE+'='+val+';path=/;max-age=604800;samesite=Lax';
  }

  // Apply current cookie state to DOM (idempotent; safe on htmx:afterSwap).
  // SSR already emits data-collapsed="true" for known-collapsed groups;
  // this handles any group swapped in after initial load and reconciles
  // cross-tab cookie drift when called at IIFE end.
  //
  // SSR/JS invariant: a group containing the active item is ALWAYS expanded.
  // This mirrors the server-side guard in toNavGroups (shell/layout.templ):
  //   "if item.Active { out[last].Collapsed = false }"
  // Both sides MUST stay in lockstep — forcing collapse here would hide the
  // current-page wayfinding indicator after JS runs (a reverse flash + a11y bug).
  function groupsApply(){
    var collapsed=readGroups();
    document.querySelectorAll('button.sidebar-group-label[data-group]').forEach(function(btn){
      var name=btn.getAttribute('data-group');
      var group=btn.closest('.sidebar-group');
      if(!group) return;
      // Mirror the SSR guard: always expand a group that contains the active item,
      // regardless of the cookie. Collapsing it hides the active wayfinding link.
      if(group.querySelector('.sidebar-item.active')){
        group.removeAttribute('data-collapsed');
        btn.setAttribute('aria-expanded','true');
        return;
      }
      if(collapsed.has(name)){
        group.setAttribute('data-collapsed','true');
        btn.setAttribute('aria-expanded','false');
      } else {
        group.removeAttribute('data-collapsed');
        btn.setAttribute('aria-expanded','true');
      }
    });
  }

  // Delegated click: toggle data-collapsed and rewrite cookie.
  document.addEventListener('click',function(e){
    var btn=e.target.closest('button.sidebar-group-label[data-group]');
    if(!btn) return;
    var group=btn.closest('.sidebar-group');
    if(!group) return;
    var name=btn.getAttribute('data-group');
    var collapsed=readGroups();
    if(group.hasAttribute('data-collapsed')){
      group.removeAttribute('data-collapsed');
      btn.setAttribute('aria-expanded','true');
      collapsed.delete(name);
    } else {
      group.setAttribute('data-collapsed','true');
      btn.setAttribute('aria-expanded','false');
      collapsed.add(name);
    }
    writeGroups(collapsed);
  });

  // Re-apply after HTMX swaps (mirrors gdSortableInit pattern above).
  document.addEventListener('htmx:afterSwap',groupsApply);
  // Reconcile cross-tab cookie drift on initial load (SSR already covers the
  // normal single-tab flow; this catches cookies mutated in another tab).
  groupsApply();
})();

;(function(){
  // ---------------------------------------------------------------------------
  // sidebar-parent expand/collapse — delegated click toggle for nav items with
  // Children (one-level submenus). Persists collapsed state in cookie sb-s
  // (URL-encoded, comma-separated item IDs, collapsed-only to keep the value small).
  // ADDITIVE ONLY: early-returns when e.target is not inside .sidebar-parent,
  // so pages without submenu markup are completely unaffected.
  // Re-init on htmx:afterSwap applies current cookie state to new content.
  //
  // SSR/JS invariant: a parent carrying data-has-active-child is ALWAYS expanded,
  // mirroring the server-side hasActiveChild guard in layout.templ.
  // Both sides MUST stay in lockstep — collapsing an active-child parent hides
  // the current-page wayfinding link (a11y + UX regression).
  // ---------------------------------------------------------------------------

  var SUB_COOKIE='sb-s';

  // Extract the nav-id from a sidebar-item's inline anchor-name style.
  // Returns '' when the style attribute is absent or has no --nav-<id>.
  function navIdOf(link){
    var style=link&&link.getAttribute('style');
    if(!style) return '';
    var m=style.match(/anchor-name:\s*--nav-([^;"\s]+)/);
    return m?m[1]:'';
  }

  // Read the sb-s cookie and return a Set of collapsed item IDs.
  function readSubs(){
    var m=document.cookie.match(/(?:^|;\s*)sb-s=([^;]*)/);
    if(!m||!m[1]) return new Set();
    var raw;
    try{raw=decodeURIComponent(m[1]);}catch(ex){raw=m[1];}
    return new Set(raw.split(',').map(function(s){return s.trim();}).filter(Boolean));
  }

  // Persist the Set back to sb-s (URL-encoded, 7-day, SameSite=Lax).
  function writeSubs(set){
    var val=encodeURIComponent(Array.from(set).join(','));
    document.cookie=SUB_COOKIE+'='+val+';path=/;max-age=604800;samesite=Lax';
  }

  // Apply current cookie state to DOM. Idempotent; safe on htmx:afterSwap.
  // SSR always renders expanded; this function collapses based on cookie.
  // Active-child parents are always kept expanded (data-has-active-child guard).
  function subsApply(){
    var collapsed=readSubs();
    document.querySelectorAll('.sidebar-parent').forEach(function(parent){
      // Mirror server guard: always expand parents with an active child.
      if(parent.hasAttribute('data-has-active-child')||parent.querySelector('.sidebar-item.active')){
        parent.removeAttribute('data-collapsed');
        return;
      }
      var link=parent.querySelector(':scope > .sidebar-item');
      if(!link) return;
      var id=navIdOf(link);
      if(!id) return;
      if(collapsed.has(id)){
        parent.setAttribute('data-collapsed','true');
      }else{
        parent.removeAttribute('data-collapsed');
      }
    });
  }

  // Delegated click: clicking a parent navLink toggles its submenu.
  // e.preventDefault() stops navigation to parent.URL; users needing the
  // parent page can right-click or keyboard-navigate.
  // Active-child parents are exempt: they stay expanded and navigate normally.
  document.addEventListener('click',function(e){
    var link=e.target.closest('.sidebar-parent > .sidebar-item');
    if(!link) return;
    var parent=link.closest('.sidebar-parent');
    if(!parent) return;
    // Always expand (and navigate) when a child is active.
    if(parent.hasAttribute('data-has-active-child')||parent.querySelector('.sidebar-item.active')) return;
    e.preventDefault();
    var id=navIdOf(link);
    var collapsed=readSubs();
    if(parent.hasAttribute('data-collapsed')){
      parent.removeAttribute('data-collapsed');
      if(id) collapsed.delete(id);
    }else{
      parent.setAttribute('data-collapsed','true');
      if(id) collapsed.add(id);
    }
    writeSubs(collapsed);
  });

  document.addEventListener('htmx:afterSwap',subsApply);
  subsApply();
})();

;(function(){
  // ---------------------------------------------------------------------------
  // theme-toggle — light/dark switch persisted in cookie sb-t (server-readable,
  // same recipe as sb-c/sb-g/sb-s: path=/;max-age=604800;samesite=Lax). Flips
  // the dark class on <html> immediately (no reload); the SSR reads the cookie
  // on the next page load so there is no flash-of-wrong-theme.
  // ADDITIVE ONLY: delegated document listener early-returns when the click is
  // not on #theme-toggle, so pages without the markup are unaffected.
  // CSP-clean: no inline handlers (script-src 'self' 'unsafe-eval' — no
  // 'unsafe-inline'). Survives htmx:afterSwap because the listener is on
  // document, not on the button element.
  // ---------------------------------------------------------------------------
  var THEME_COOKIE='sb-t';

  function currentTheme(){
    return document.documentElement.classList.contains('dark')?'dark':'light';
  }

  // The label names the ACTION (switch to the other theme). The server renders
  // both wordings on the button (data-label-to-light / data-label-to-dark) in
  // the panel's language, so this script carries no user-visible text of its
  // own; the English fallbacks only cover markup from before those attributes.
  function themeToggleLabel(btn,dark){
    return dark
      ?(btn.getAttribute('data-label-to-light')||'Switch to light theme')
      :(btn.getAttribute('data-label-to-dark')||'Switch to dark theme');
  }

  function setTheme(theme){
    var dark=theme!=='light';
    document.documentElement.classList.toggle('dark',dark);
    document.documentElement.classList.toggle('light',!dark);
    document.cookie=THEME_COOKIE+'='+(dark?'dark':'light')+';path=/;max-age=604800;samesite=Lax';
    // Keep the theme setting's light/dark radios (settings page) in step with
    // the sidebar toggle, whichever one was used.
    var modes=document.querySelectorAll('input[name="theme-mode"]');
    for(var i=0;i<modes.length;i++) modes[i].checked=modes[i].value===(dark?'dark':'light');
    var btn=document.getElementById('theme-toggle');
    if(btn){
      btn.setAttribute('aria-label',themeToggleLabel(btn,dark));
      btn.setAttribute('aria-pressed',dark?'false':'true');
    }
  }

  // Delegated click — survives htmx swaps (listener on document, not button).
  document.addEventListener('click',function(e){
    if(!e.target.closest('#theme-toggle')) return;
    e.preventDefault();
    setTheme(currentTheme()==='dark'?'light':'dark');
  });

  // Theme rows (components.ThemeSkinControlView / ThemeModeControlView, from
  // shell.ThemeRows on the settings Appearance page). A mode change applies at once through the same setTheme.
  // A skin change is stored in cookie sb-k (one year) and the page reloads: a
  // skin's CSS is only in the page when the server rendered that skin. The
  // server compares the value with the panel's allowed list, so the cookie is
  // only a request.
  document.addEventListener('change',function(e){
    var t=e.target;
    if(!t||t.type!=='radio'||!t.checked) return;
    if(t.name==='theme-mode'){
      setTheme(t.value);
    }else if(t.name==='theme-skin'){
      document.cookie='sb-k='+encodeURIComponent(t.value)+';path=/;max-age=31536000;samesite=Lax';
      // A reload drops keyboard focus (arrow keys change the radio): remember
      // which option had it and restore it on the next page.
      try{sessionStorage.setItem('gp-focus-skin',t.value);}catch(err){/* storage blocked: focus is lost, nothing else */}
      window.location.reload();
    }
  });

  (function restoreSkinFocus(){
    var v=null;
    try{v=sessionStorage.getItem('gp-focus-skin');sessionStorage.removeItem('gp-focus-skin');}catch(err){return;}
    if(!v) return;
    var radios=document.querySelectorAll('input[name="theme-skin"]');
    for(var i=0;i<radios.length;i++){
      if(radios[i].value===v){radios[i].focus();break;}
    }
  })();

  // Phone sub-navigation is a scrolling row: bring the current page into view.
  (function revealActiveSettingsTab(){
    var cur=document.querySelector('.gp-set-nav-item[aria-current="page"]');
    var nav=cur&&cur.closest('.gp-set-nav');
    if(!nav||nav.scrollWidth<=nav.clientWidth) return;
    nav.scrollLeft=cur.offsetLeft-(nav.clientWidth-cur.offsetWidth)/2;
  })();

  // Re-sync aria-label and aria-pressed after htmx swap (button may be
  // re-rendered by SSR with values derived from the cookie, which should match
  // — this reconciles any cross-tab cookie drift, mirroring groupsApply/
  // subsApply pattern). Missing the aria-pressed re-sync here is how the
  // attribute goes stale after the first swap.
  document.addEventListener('htmx:afterSwap',function(){
    var btn=document.getElementById('theme-toggle');
    if(!btn) return;
    var dark=currentTheme()==='dark';
    btn.setAttribute('aria-label',themeToggleLabel(btn,dark));
    btn.setAttribute('aria-pressed',dark?'false':'true');
  });
})();

;(function(){
  // ---------------------------------------------------------------------------
  // Mobile off-canvas drawer — hamburger open / backdrop-click or Esc close.
  // Keyboard pattern borrowed from pm7 setupKeyboardNavigation, re-namespaced.
  // ADDITIVE ONLY: all listeners guard on element presence and .sidebar--open
  // state so desktop layout (≥768px) and pages without the markup are unaffected.
  // CSP-clean: delegated document listeners, no inline handlers.
  // ---------------------------------------------------------------------------
  var sb=document.getElementById('sidebar');
  var overlay=document.getElementById('sidebar-overlay');
  var toggle=document.getElementById('sidebar-mobile-toggle');

  // Set initial aria-expanded state (not emitted by SSR to avoid clashing with
  // server-rendered aria-expanded on group buttons; JS owns this attribute).
  if(toggle) toggle.setAttribute('aria-expanded','false');

  function openDrawer(){
    if(!sb) return;
    sb.classList.add('sidebar--open');
    if(overlay){overlay.classList.add('sidebar-overlay--visible');overlay.removeAttribute('aria-hidden');}
    if(toggle) toggle.setAttribute('aria-expanded','true');
  }

  function closeDrawer(){
    if(!sb) return;
    sb.classList.remove('sidebar--open');
    if(overlay){overlay.classList.remove('sidebar-overlay--visible');overlay.setAttribute('aria-hidden','true');}
    if(toggle) toggle.setAttribute('aria-expanded','false');
  }

  // Delegated hamburger click — toggle open/close.
  document.addEventListener('click',function(e){
    if(!toggle||!e.target.closest('#sidebar-mobile-toggle')) return;
    if(sb&&sb.classList.contains('sidebar--open')){closeDrawer();}else{openDrawer();}
  });

  // Delegated backdrop click — close.
  document.addEventListener('click',function(e){
    if(!overlay||!e.target.closest('#sidebar-overlay')) return;
    closeDrawer();
  });

  // Destructive-form confirmation — CSP-compliant replacement for the inline
  // onsubmit="return confirm(...)" this form used to carry, for the same
  // reason as the copy buttons above: the page CSP is
  // `script-src 'self' 'unsafe-eval'` with no 'unsafe-inline', so an inline
  // handler never runs. It failed silently and open — the browser dropped
  // the handler, the form submitted anyway, and the row was deleted with no
  // prompt. Any form carrying data-confirm is gated here instead.
  //
  // The message comes from the attribute rather than being built in JS, so
  // the server owns the wording and the browser owns nothing but the prompt.
  // Reading it via getAttribute also means a title containing a quote is
  // already unescaped by the HTML parser — the old inline version pasted the
  // title into a JS string literal, where a quote would have broken it.
  document.addEventListener('submit',function(e){
    var form=e.target.closest('form[data-confirm]');
    if(!form) return;
    if(!window.confirm(form.getAttribute('data-confirm'))) e.preventDefault();
  });
  // Undo window — the only part of delete-with-undo that cannot be rendered by
  // the server. An element carrying data-undo-after="<ms>" disappears after
  // that long: a dimmed table row, or the toast a detail-page delete leaves on
  // the list.
  //
  // If this file fails to load, the row stays dimmed and the toast stays put
  // forever. That is the SAFE direction and it is chosen, not incidental: a
  // stale visible row is something the operator can act on, whereas a row that
  // vanished on a timer that did not run is indistinguishable from a delete
  // they never made. Nothing here performs the delete — that already happened
  // server-side — so a missing timer costs tidiness, never data.
  //
  // armUndoTimers is idempotent per element (data-undo-armed), because htmx
  // swaps re-run it over nodes that may already be counting down.
  function armUndoTimers(root){
    var nodes=(root||document).querySelectorAll('[data-undo-after]');
    for(var i=0;i<nodes.length;i++){
      (function(el){
        if(el.getAttribute('data-undo-armed')==='1') return;
        el.setAttribute('data-undo-armed','1');
        var ms=parseInt(el.getAttribute('data-undo-after'),10);
        if(!(ms>0)) return;
        setTimeout(function(){
          if(!el.parentNode) return;
          el.classList.add('undo-expired');
          // let the fade finish before the node goes
          setTimeout(function(){ if(el.parentNode) el.parentNode.removeChild(el); },200);
        },ms);
      })(nodes[i]);
    }
  }
  armUndoTimers(document);
  // htmx replaces the row with its deleted placeholder, so the new node needs
  // arming; afterSwap fires for the swapped-in content.
  document.addEventListener('htmx:afterSwap',function(e){
    armUndoTimers(e.target && e.target.parentNode ? e.target.parentNode : document);
  });
  // Stepper — on narrow screens the steps scroll horizontally inside .stepper;
  // bring the current step to the middle of its own box. Scrolls the container,
  // not the page (scrollIntoView would also move the document).
  function centerSteppers(root){
    var cur=root.querySelectorAll('.stepper [aria-current="step"]');
    for(var i=0;i<cur.length;i++){
      var box=cur[i].closest('.stepper');
      if(!box||box.scrollWidth<=box.clientWidth) continue;
      var b=box.getBoundingClientRect(), c=cur[i].getBoundingClientRect();
      box.scrollLeft+=(c.left+c.width/2)-(b.left+b.width/2);
    }
  }
  centerSteppers(document);
  document.addEventListener('htmx:afterSwap',function(e){
    centerSteppers(e.target&&e.target.parentNode?e.target.parentNode:document);
  });
  // Esc — close drawer and return focus to hamburger.
  document.addEventListener('keydown',function(e){
    if(e.key!=='Escape') return;
    if(!sb||!sb.classList.contains('sidebar--open')) return;
    // an open bell panel takes this Escape first (the browser closes it); the drawer waits for the next one
    if(document.querySelector('#gp-notif-pop:popover-open')) return;
    closeDrawer();
    if(toggle) toggle.focus();
  });
})();

;(function(){
  // Notifications bell: a disclosure on a native popover="auto". The browser owns
  // open (popovertarget), Escape (focus returns to the bell) and outside click; this
  // block adds three things it cannot know. (1) The list is fetched by htmx every
  // time the panel opens (never stale). (2) Tab leaving the panel closes it (a
  // disclosure, not a modal). (3) A list swap that replaces the focused control
  // (Mark read) would drop focus to <body>: the focused row's index is read before
  // the swap and focus moves to the same row's first control after it. No state
  // outlives one swap. The markup exists only when a NotificationSource is set.
  var bell=document.querySelector('[data-gp-bell]');
  var pop=document.getElementById('gp-notif-pop');
  if(!bell||!pop) return;
  var at=-1, first=false;
  // The same query that makes the panel a bottom sheet (notifStyles): the sheet
  // covers the bell, so there focus moves into the panel on open and the panel closes
  // when focus returns to the bell. On the desktop focus stays on the bell.
  var sheet=window.matchMedia('(max-width:767px)');
  function head(){return pop.querySelector('.gp-np-all')||pop.querySelector('.gp-np-foot a')||pop;}
  pop.addEventListener('toggle',function(e){
    if(e.newState==='closed'){ at=-1; first=false; return; }
    if(sheet.matches){ first=true; head().focus(); }
    if(window.htmx) htmx.ajax('GET',bell.dataset.menuUrl,{target:'#gp-notif-body',swap:'innerHTML'});
  });
  function leave(e){
    var to=e.relatedTarget;
    if(pop.matches(':popover-open')&&to&&!pop.contains(to)&&to!==bell) pop.hidePopover();
  }
  pop.addEventListener('focusout',leave);
  bell.addEventListener('focusout',leave);
  bell.addEventListener('focus',function(){
    if(sheet.matches&&pop.matches(':popover-open')) pop.hidePopover();
  });
  function isBody(e){return e.detail&&e.detail.target&&e.detail.target.id==='gp-notif-body';}
  // A list swap replaces the focused control: remember the row (or the footer, -2)
  // before it and put focus on its replacement after, instead of letting it drop to <body>.
  document.body.addEventListener('htmx:beforeSwap',function(e){
    var a=document.activeElement;
    if(!isBody(e)||a===pop||!pop.contains(a)) return;
    var li=a.closest('.gp-np-item');
    at=li?Array.prototype.indexOf.call(li.parentNode.children,li):(a.closest('.gp-np-foot')?-2:0);
  });
  document.body.addEventListener('htmx:afterSettle',function(e){
    if(!isBody(e)||!pop.matches(':popover-open')) return;
    if(first){ first=false; at=-1; head().focus(); return; }
    if(at===-1) return;
    var i=at; at=-1;
    var a=document.activeElement;
    if(a!==pop&&pop.contains(a)) return;
    var t=null;
    if(i>=0){
      var rows=pop.querySelectorAll('.gp-np-item');
      for(var k=i;k<rows.length&&!t;k++) t=rows[k].querySelector('a,button');
    }
    (t||pop.querySelector('.gp-np-foot a')||pop).focus();
  });
})();

;(function(){
  // Inbox pages (components.SplitView, ThreadView, ComposerView, Sheet). Everything
  // here works without a script as links, forms, popovers and radio buttons; this
  // block adds what those cannot do. All listeners are delegated, so a swapped pane
  // needs no second start.
  var phone=window.matchMedia('(max-width:767px)');
  var keys=window.matchMedia('(hover:hover) and (pointer:fine)');
  var root=document.documentElement;
  function split(){return document.querySelector('.gp-split');}

  // A laptop has room for three panes only beside the icon rail. The operator's own
  // choice (sb-c, either value) wins, and nothing is stored here.
  var side=document.getElementById('sidebar');
  if(side&&split()&&!/(?:^|;\s*)sb-c=/.test(document.cookie)&&window.matchMedia('(min-width:768px) and (max-width:1359px)').matches){
    side.style.transition='none';
    side.classList.add('collapsed');
    void side.offsetWidth;
    side.style.transition='';
  }

  // The open row is on screen in a long list. Scrolls the pane, never the page.
  var row=document.querySelector('.gp-inbox [aria-current]'), box=row&&row.closest('.gp-pane-body');
  if(box){
    var a=row.getBoundingClientRect(), b=box.getBoundingClientRect();
    if(a.top<b.top||a.bottom>b.bottom) box.scrollTop+=(a.top+a.height/2)-(b.top+b.height/2);
  }

  // An on-screen keyboard covers the page instead of shrinking it (iOS). The split
  // view takes the height that is left; a pinch zoom is not a keyboard.
  var vv=window.visualViewport;
  function fit(){
    if(!split()) return;
    if(vv.scale<1.05&&window.innerHeight-vv.height>80){
      root.style.setProperty('--gp-vh',vv.height+'px');
      window.scrollTo(0,0);
    }else root.style.removeProperty('--gp-vh');
  }
  if(vv){ vv.addEventListener('resize',fit); vv.addEventListener('scroll',fit); }

  // The folded aside is a fragment. Its way back is the browser's when this page
  // opened it, so the history does not grow with every look at it.
  var opened=false, opener=null;
  function asideOpen(){return !!document.querySelector('.gp-split-aside:target,.gp-split-aside :target');}
  function closeAside(){
    if(opened){opened=false;history.back();}else location.hash='gp-main';
  }
  document.addEventListener('click',function(e){
    var l=e.target.closest('a[href^="#"]');
    if(!l||e.metaKey||e.ctrlKey) return;
    if(l.hash!=='#gp-main'){
      var to=document.getElementById(l.hash.slice(1));
      if(to&&to.closest('.gp-split-aside')&&l.closest('[data-gp-pane]')){
        // A menu can point to a section of the customer pane itself. Return
        // its body before following the fragment, without an empty Back step.
        e.preventDefault();
        var visit=function(){
          location.replace(l.hash);
          to.focus({preventScroll:true});
          to.scrollIntoView({block:'start'});
        };
        if(asideOpen()&&history.state&&history.state.gpView){
          // The previous entry is the customer pane already. Move that
          // entry to the section rather than stacking the same pane twice.
          window.addEventListener('popstate',visit,{once:true});
          leavePane();
        }else{
          if(!asideOpen()){opened=true; opener=paneSource;}
          revealPane(null);
          visit();
        }
        return;
      }
      if(to&&to.closest('.gp-split-aside')&&!asideOpen()){ opened=true; opener=l; }
      return;
    }
    if(!opened) return;
    e.preventDefault();
    closeAside();
  });
  // However it closed, focus goes back to the link that opened it.
  window.addEventListener('hashchange',function(){
    if(asideOpen()) return;
    var to=opener&&(opener.isConnected?opener:twin(called(opener)));
    if(to) to.focus();
    opened=false; opener=null;
  });
  document.addEventListener('keydown',function(e){
    if(e.key!=='Escape'||e.defaultPrevented||e.isComposing||document.querySelector(':popover-open,.gp-sheet[open],[data-gp-lookup][data-gp-open]')) return;
    if(currentPane()) leavePane(); else if(asideOpen()) closeAside();
  });

  // Inline sheets share the aside. Keep the original nodes (including both
  // scroll positions and the composer) and put only a view id in history.
  var paneSource=null, paneReturn=null;
  function currentPane(){return document.querySelector('.gp-split-aside>[data-gp-pane]:not([hidden])');}
  function paneByID(id){
    var p=id&&document.getElementById(id);
    return p&&p.matches('.gp-split-aside>[data-gp-pane]')?p:null;
  }
  function revealPane(next){
    var last=currentPane();
    if(last===next) return;
    // OpenInSheet syncs the opening GET on the pane. Leaving its menu
    // cancels that read, so a late response cannot undo Back. Submissions
    // sync on their own form and must still report their outcome.
    var aside=(next||last).parentNode;
    if(window.htmx) aside.querySelectorAll(':scope>[data-gp-pane][data-gp-form]').forEach(function(s){
      if(s!==next) htmx.trigger(s,'htmx:abort');
    });
    if(last) last.hidden=true;
    if(next) next.hidden=false;
    aside.setAttribute('data-gp-motion',next?'forward':'back');
    var focus=next||paneReturn||paneSource;
    if(!next) paneReturn=paneSource=null;
    if(focus&&!focus.isConnected) focus=twin(called(focus));
    if(focus) focus.focus({preventScroll:true});
  }
  function enterPane(s,link){
    var last=currentPane();
    if(last===s) return;
    if(!last) paneSource=link||document.activeElement;
    // Changing tools in the same column does not make the operator step
    // through every tool to get back to the conversation.
    // A reload keeps the entry but drops the pane's in-memory nodes.
    // Reuse that entry or Back would immediately reveal the same form.
    var st=history.state, reuse=last||st&&(st.gpView===null||paneByID(st.gpView));
    history[reuse?'replaceState':'pushState'](reuse?Object.assign({},st,{gpView:s.id}):{gpView:s.id},'');
    var k=paneEntry();
    if(k) paneKeys.add(k);
    revealPane(s);
  }
  // A reload keeps view ids but drops the nodes they named. Restore only
  // visits created here, even if another form now occupies the same pane.
  var paneKeys=new Set();
  function paneEntry(){
    var entry=window.navigation&&window.navigation.currentEntry;
    return entry&&entry.key;
  }
  // Without entry keys we can still retire the pane at load. Leave a
  // reusable slot for its next open and preserve unrelated history state.
  if(!paneEntry()&&history.state&&paneByID(history.state.gpView)&&!currentPane()){
    history.replaceState(Object.assign({},history.state,{gpView:null}),'');
  }
  function leavePane(field){
    if(!currentPane()) return;
    paneReturn=field||null;
    if(history.state&&history.state.gpView) history.back(); else revealPane(null);
  }
  window.addEventListener('popstate',function(e){
    var to=paneByID(e.state&&e.state.gpView);
    var k=paneEntry();
    if(to&&((k&&!paneKeys.has(k))||(to.hasAttribute('data-gp-form')&&!to.gpPage))) to=null;
    if(!to&&!currentPane()) return;
    var f=paneReturn;
    revealPane(to);
    if(!to&&f&&asideOpen()) returnToMain(f);
  });
  document.addEventListener('click',function(e){
    var b=e.target.closest('[data-gp-view]'), to=b&&paneByID(b.getAttribute('aria-controls'));
    if(to) enterPane(to,b);
  });

  // A refresh replaces every line of a thread. A screen reader hears only the new
  // ones: not those it had, nor older ones added above them. An out-of-band swap runs
  // inside a normal one and fires its event for every element settled so far, so each
  // kind keeps its own lines and spends them once, on the thread they came from.
  function lines(t){return Array.prototype.slice.call(t.querySelectorAll('.gp-thread-lines>li'));}
  function text(li){return li.textContent;}
  function listID(t){var l=t.querySelector('.gp-thread-lines');return l&&l.id;}
  function hearNew(before,after){
    var had=null, id;
    document.addEventListener(before,function(e){
      var t=e.detail.target&&e.detail.target.closest('.gp-thread');
      had=t&&lines(t).map(text);
      id=t&&listID(t);
    });
    document.addEventListener(after,function(e){
      var t=had&&e.target.closest('.gp-thread');
      if(!t||listID(t)!==id) return;
      var seen=!had.length;
      lines(t).forEach(function(li){
        var at=had.indexOf(text(li));
        if(at>=0) had.splice(at,1);
        if(at>=0&&!li.matches('.gp-line-more')) seen=true;
        if(at>=0||!seen) li.setAttribute('aria-live','off');
      });
      had=null;
    });
  }
  hearNew('htmx:beforeSwap','htmx:afterSwap');
  hearNew('htmx:oobBeforeSwap','htmx:oobAfterSwap');

  // A refresh may replace the control that has the focus. Its twin in the new content
  // takes the focus over and nothing scrolls: the same link or words that send
  // the same, by a form or by attributes. Two that look alike are no twin, as Enter would do something
  // else. One answer is swapped in without a pause, so what it took is forgotten after it.
  var lost=null;
  function called(el){
    var sends=el.form?[el.getAttribute('formaction')||el.form.getAttribute('action'),el.name,el.value]:[];
    if(el.form) new FormData(el.form).forEach(function(v,k){ if(k!=='_csrf') sends.push(k,String(v)); });
    Array.prototype.forEach.call(el.attributes,function(a){ if(/^(hx|data)-/.test(a.name)) sends.push(a.name,a.value); });
    return JSON.stringify([el.tagName,el.id||[el.getAttribute('href')||el.getAttribute('aria-label')||el.textContent,sends]]);
  }
  function twin(name){
    var same=Array.prototype.filter.call(document.querySelectorAll('.gp-split :is(a,button,summary)'),function(el){return seen(el)&&called(el)===name;});
    return same.length===1?same[0]:null;
  }
  ['htmx:beforeSwap','htmx:oobBeforeSwap'].forEach(function(name){
    document.addEventListener(name,function(e){
      var a=document.activeElement, t=e.detail.target;
      if(e.detail.shouldSwap&&t&&t.closest('.gp-split')&&t.contains(a)){ lost=called(a); setTimeout(function(){ lost=null; }); }
    });
  });
  ['htmx:oobAfterSwap','htmx:afterSwap'].forEach(function(name){
    document.addEventListener(name,function(){
      var to=lost!==null&&document.activeElement===document.body&&twin(lost);
      if(to) to.focus({preventScroll:true});
    });
  });

  // A phone's sheet takes the focus, which also puts the keyboard away. toggle does
  // not bubble, hence the capture.
  document.addEventListener('toggle',function(e){
    var s=e.target;
    if(e.newState==='open'&&s.matches&&(s.matches('.gp-composer-channels')||s.matches('.gp-sheet[popover]')&&phone.matches)) s.focus({preventScroll:true});
  },true);
  function closeSheet(el){
    var s=el.closest('.gp-sheet,.gp-composer-channels');
    if(s&&s.matches(':popover-open')) s.hidePopover();
  }
  // Tab brings a chip of a scrolled row fully into view; the browser leaves one that
  // shows in part where it is.
  document.addEventListener('focusin',function(e){
    if(e.target.matches('.gp-pick-bar :focus-visible')) e.target.scrollIntoView({block:'nearest',inline:'nearest'});
  });
  // Tab out of a sheet closes it, and a sheet it was opened from.
  document.addEventListener('focusout',function(e){
    var s=e.target.closest('.gp-sheet,.gp-composer-channels'), to=e.relatedTarget;
    if(!s||!to||to.closest(':popover-open')) return;
    document.querySelectorAll('.gp-sheet:popover-open,.gp-composer-channels:popover-open').forEach(function(o){o.hidePopover();});
  });
  document.addEventListener('submit',function(e){
    var s=e.target.closest('.gp-sheet');
    if(s&&!(phone.matches&&s.hasAttribute('data-gp-stay'))) closeSheet(e.target);
  });

  // OpenInSheet: a link whose page opens in a form. The sheet shows once the
  // form is in it; what cannot be fetched, or has no sheet here, opens as the page it is.
  document.addEventListener('click',function(e){
    var l=e.target.closest('[data-gp-opens]'), x=e.target.closest('[data-gp-close]');
    if(x){
      var parent=x.closest('.gp-sheet');
      if(parent.hasAttribute('data-gp-pane')) leavePane(); else parent.close();
    }
    if(l&&(e.ctrlKey||e.metaKey||e.shiftKey||!document.getElementById(l.getAttribute('data-gp-opens')))) e.stopImmediatePropagation();
    else if(l){
      // The form in it is on its way: show that one, a fresh one would take its place.
      var s=document.getElementById(l.getAttribute('data-gp-opens'));
      var keep=s.querySelector('form[data-gp-sending]')||(s.gpEdited&&s.gpPage===l.href&&!s.contains(l));
      var draft=!keep&&s.gpDrafts&&s.gpDrafts.get(l.href);
      if(keep||draft){
        e.preventDefault(); e.stopImmediatePropagation();
        if(window.htmx&&s.hasAttribute('data-gp-pane')) htmx.trigger(s,'htmx:abort');
        if(draft) restoreDraft(s,l,draft);
        showForm(s,l);
        if(draft) s.scrollTop=draft.top;
      }
    }
  },true);
  document.addEventListener('input',function(e){
    var s=e.target.closest('[data-gp-pane][data-gp-form]');
    if(s) s.gpEdited=true;
  });
  // Several links can share one form pane. Park edited nodes only as
  // another page arrives. Keep their controls and listeners, not a second
  // copy of their values in storage or history. Only one set of ids is live.
  function keepDraft(s){
    if(!s.gpEdited||!s.gpPage) return;
    var body=s.querySelector('.gp-sheet-body'), nodes=document.createDocumentFragment();
    if(!s.gpDrafts) s.gpDrafts=new Map();
    s.gpDrafts.set(s.gpPage,{nodes:nodes,top:s.scrollTop,title:s.getAttribute('aria-label')});
    while(body.firstChild) nodes.appendChild(body.firstChild);
  }
  function restoreDraft(s,l,saved){
    keepDraft(s);
    s.gpDrafts.delete(l.href);
    s.querySelector('.gp-sheet-body').replaceChildren(saved.nodes);
    s.gpPage=l.href;
    s.gpEdited=true;
    formTitle(s,saved.title);
  }
  function showForm(s,link){
    if(s.hasAttribute('data-gp-pane')) enterPane(s,link);
    else if(!s.open){ if(link) focusOpener(link); s.showModal(); }
  }
  function formOpener(e){
    var c=e.detail.requestConfig, el=c&&c.elt;
    return el&&el.matches('[data-gp-opens]')?el:null;
  }
  function submitted(e){
    var t=(e.detail.requestConfig||e.detail).triggeringEvent;
    return !!t&&t.type==='submit';
  }
  function formSheet(el){return el&&el.closest&&el.closest('.gp-sheet[data-gp-form]');}
  // A closed native control may truncate a long option or put the month
  // first in a day-first application. The control still owns focus, validity,
  // the picker and the submitted value. Only its resting text is enhanced.
  var localTime='.gp-local-time>input[type=datetime-local][data-gp-empty]';
  var fieldControl='.field>:is(input[type=date],select[data-gp-wide]:not([multiple]):not([size]))';
  var inlineFields='.gp-split-aside form.gp-form[data-gp-fields] '+fieldControl;
  var eagerReadouts=localTime+','+inlineFields;
  var readable='.gp-sheet[data-gp-pane][data-gp-form] '+fieldControl;
  var readables=readable+','+eagerReadouts;
  // WebKit can paint a plausible appointment in an empty field. Preserve the
  // native display during partial entry and whenever seconds are significant.
  function timeLabel(el,lang){
    if(el.type!=='datetime-local'||el.validity.badInput) return '';
    if(!el.value) return el.getAttribute('data-gp-empty');
    if(!/T\d\d:\d\d$/.test(el.value)||Number(el.step||60)%60!==0||!Number.isFinite(el.valueAsNumber)) return '';
    // Both valueAsNumber and UTC formatting preserve the entered wall clock.
    try{ return new Date(el.valueAsNumber).toLocaleString(lang,{dateStyle:'medium',timeStyle:'short',timeZone:'UTC'}); }
    catch(err){ return ''; }
  }
  function readout(el){
    var out=el.nextElementSibling, text='', date=el.valueAsDate, blank=false;
    if(out&&!out.hasAttribute('data-gp-readout')) out=null;
    if(el.matches(localTime)){
      var owner=el.closest('[lang]');
      text=timeLabel(el,owner&&owner.lang||undefined);
      blank=!el.value;
    }else if(date&&!el.validity.badInput){
      var lang=el.closest('[lang]');
      try{ text=date.toLocaleDateString(lang&&lang.lang||undefined,{day:'numeric',month:'long',year:'numeric',timeZone:'UTC'}); }
      catch(err){ /* Leave the native date visible for an unknown locale. */ }
    }else if(el.type==='date'&&!el.value&&!el.validity.badInput&&el.matches(inlineFields)){
      text=el.getAttribute('data-gp-empty');
      blank=true;
    }else if(el.selectedOptions&&el.selectedOptions.length) text=el.selectedOptions[0].label;
    if(!text){ if(out) out.remove(); return; }
    if(!out){
      out=document.createElement('span');
      out.setAttribute('data-gp-readout','');
      out.setAttribute('aria-hidden','true');
      el.after(out);
    }
    out.toggleAttribute('data-gp-blank',blank);
    out.textContent=text;
  }
  function initReadouts(root){
    if(root.matches&&root.matches(eagerReadouts)) readout(root);
    root.querySelectorAll(eagerReadouts).forEach(readout);
  }
  function pageReadouts(){initReadouts(document);}
  document.querySelectorAll(inlineFields).forEach(readout);
  window.addEventListener('pageshow',pageReadouts);
  document.addEventListener('htmx:historyRestore',pageReadouts);
  document.addEventListener('htmx:load',function(e){
    initReadouts(e.detail&&e.detail.elt||e.target);
  });
  function updateReadout(e){ if(e.target.matches&&e.target.matches(readables)) readout(e.target); }
  document.addEventListener('input',updateReadout);
  document.addEventListener('change',updateReadout);
  document.addEventListener('focusout',updateReadout);
  document.addEventListener('reset',function(e){
    var f=e.target;
    if(f.querySelector&&f.querySelector(readables)) setTimeout(function(){f.querySelectorAll(readables).forEach(readout);});
  });
  document.addEventListener('htmx:beforeSwap',function(e){
    var s=formSheet(e.detail.target);
    if(!s) return;
    if(e.detail.xhr.status===422){ e.detail.shouldSwap=true; e.detail.isError=false; }
    var el=formOpener(e);
    if(!el||!s.hasAttribute('data-gp-pane')||!e.detail.shouldSwap) return;
    if(s.gpBaseTitle===undefined) s.gpBaseTitle=s.getAttribute('aria-label');
    if(s.querySelector('form[data-gp-sending]')) e.detail.shouldSwap=false;
    else if(s.gpPage!==el.href) keepDraft(s);
  });
  // The dialog gives the focus back to what had it, so that has to be a control that
  // is still there: the opener, or what opened the menu it stands in.
  function focusOpener(el){
    var menu=el.closest('[popover]');
    document.querySelectorAll('.gp-sheet:popover-open').forEach(function(o){o.hidePopover();});
    [el].concat(menu?Array.from(document.querySelectorAll('[popovertarget="'+CSS.escape(menu.id)+'"]')):[]).some(function(b){
      b.focus({preventScroll:true});
      return document.activeElement===b;
    });
  }
  function formTitle(s,fallback){
    var h=s.querySelector('.gp-sheet-body h2'), title=h?h.textContent:fallback;
    if(title!=null){ s.querySelector('.gp-sheet-head h2').textContent=title; s.setAttribute('aria-label',title); }
  }
  document.addEventListener('htmx:afterSwap',function(e){
    var s=formSheet(e.target), el=formOpener(e);
    if(!s) return;
    s.querySelectorAll(readable).forEach(readout);
    formTitle(s,el&&s.gpBaseTitle);
    if(el){
      s.gpEdited=false;
      showForm(s,el);
      s.scrollTop=0; s.gpPage=el.href;
      s.focus({preventScroll:true});
    }else{
      // A refused form starts again at its first wrong field; any other answer that
      // took the focused control away leaves the focus in the sheet.
      var sent=submitted(e), bad=sent&&s.querySelector('[aria-invalid=true]');
      if(sent) showForm(s);
      // The text of a Lookup with a choice is hidden; its button stands for it, and shows
      // only once the field below has been set up.
      var look=bad&&bad.closest('[data-gp-lookup]'), change=look&&look.querySelector('.gp-lookup-chosen:not([hidden]) button');
      if(change) setTimeout(function(){change.focus();}); else if(bad) bad.focus(); else if((s.open||sent)&&!s.contains(document.activeElement)) s.focus({preventScroll:true});
      // A refusal of the whole form can stand under the foot or above what shows.
      var why=sent&&!bad&&s.querySelector('.gp-sheet-body [role=alert]');
      // Validation, recalculation and a refused submission all keep the draft.
      if(sent&&!bad&&!why&&e.detail.xhr.status<300) s.gpEdited=false;
      if(why) why.scrollIntoView({block:'nearest'});
    }
  });
  // A form on its way does not open the sheet again once it is closed.
  document.addEventListener('close',function(e){
    if(formSheet(e.target)===e.target) htmx.trigger(e.target,'htmx:abort');
  },true);
  // A submit without a good answer may have been saved or not. The form keeps what was
  // typed and says so over its buttons, also when the sheet was closed meanwhile.
  function unsent(e,why){
    var s=submitted(e)&&formSheet(e.detail.elt), f=s&&e.detail.elt.closest('form');
    if(!f) return;
    f.querySelectorAll('[data-gp-unsent]').forEach(function(o){o.remove();});
    var n=s.querySelector('template['+(why||'data-gp-unsent')+']').content.firstElementChild.cloneNode(true), row=f.querySelector('.gp-form-foot>:first-child,.gp-form-actions');
    n.setAttribute('data-gp-unsent',''); n.tabIndex=-1;
    if(row) row.before(n); else f.append(n);
    showForm(s);
    n.focus();
    return n;
  }
  // Signed out meanwhile: htmx would go to the login page and leave the typed text
  // behind. The form stays, and the login page opens beside it.
  document.addEventListener('htmx:beforeOnLoad',function(e){
    var x=e.detail.xhr, n=x.status===401&&unsent(e,'data-gp-signed-out'), a=n&&n.querySelector('a'), to=x.getResponseHeader('HX-Redirect');
    if(!n) return;
    e.preventDefault();
    e.detail.elt.closest('form').gpStale=true;
    if(to){ a.href=to; a.target='_blank'; a.rel='noopener'; } else a.remove();
  });
  // The token in that form belongs to the old session. Before it is sent again it gets
  // the one of a fresh copy of its page; without one the server refuses as before. It
  // is on its way from here on, so a second press does not send it twice.
  function renew(f){
    return fetch((formSheet(f)||{}).gpPage||f.getAttribute('data-gp-page')||location.href,{headers:{'HX-Request':'true'},signal:AbortSignal.timeout(10000)}).then(function(r){return r.ok?r.text():'';}).then(function(t){
      var now=new DOMParser().parseFromString(t,'text/html').querySelector('[name=_csrf]'), old=f.querySelector('[name=_csrf]');
      if(now&&old){ old.value=now.value; f.gpStale=false; }
    });
  }
  // A search that answers again means the reader has signed in. A form without htmx
  // gets its token here, as nothing asks before it is sent.
  document.addEventListener('htmx:afterSwap',function(e){
    var f=e.target.matches&&e.target.matches('.gp-lookup-found')&&e.target.closest('form');
    if(f&&f.gpStale) renew(f).catch(function(){});
  });
  document.addEventListener('htmx:confirm',function(e){
    var f=e.detail.elt;
    if(!f.gpStale) return;
    e.preventDefault();
    if(f.hasAttribute(SENDING)) return;
    f.setAttribute(SENDING,'');
    renew(f).then(function(){
      f.removeAttribute(SENDING);
      // htmx sends the name of the pressed button only while the button has the focus.
      var b=(e.detail.triggeringEvent||{}).submitter;
      if(b&&b.name) b.focus({preventScroll:true});
      e.detail.issueRequest(!e.detail.question);
    },function(){ f.removeAttribute(SENDING); unsent(e); });
  });
  // WebKit brings a focused field into view without the scroll padding, so under the
  // foot. Not on a press of a button or a checkbox: it would move from under the pointer.
  document.addEventListener('focusin',function(e){
    var s=formSheet(e.target);
    if(s&&e.target!==s&&e.target.matches(':focus-visible')&&!e.target.closest('.gp-form-foot,.gp-sheet-head')) e.target.scrollIntoView({block:'nearest'});
  });
  document.addEventListener('htmx:beforeSend',function(e){
    if(submitted(e)&&formSheet(e.detail.elt)) e.detail.elt.querySelectorAll('[data-gp-unsent]').forEach(function(o){o.remove();});
  });
  ['htmx:responseError','htmx:sendError','htmx:timeout'].forEach(function(name){
    document.addEventListener(name,function(e){ var el=formOpener(e); if(el) location.href=el.href; else unsent(e); });
  });

  // One message is sent once: a form that is on its way takes no second submit, by a
  // double click or by Enter. htmx says when it is back; a plain form leaves the page,
  // and pageshow frees it when Back restores that page as it was.
  var SENDING='data-gp-sending';
  document.addEventListener('submit',function(e){
    if(e.target.hasAttribute(SENDING)){ e.preventDefault(); e.stopImmediatePropagation(); }
  },true);
  function talks(f){return f.matches('.gp-composer form,.gp-thread form,.gp-sheet[data-gp-form] form');}
  document.addEventListener('submit',function(e){
    if(!e.defaultPrevented&&talks(e.target)) e.target.setAttribute(SENDING,'');
  });
  document.addEventListener('htmx:beforeSend',function(e){
    if(talks(e.detail.elt)) e.detail.elt.setAttribute(SENDING,'');
  });
  document.addEventListener('htmx:afterRequest',function(e){e.detail.elt.removeAttribute(SENDING);});
  window.addEventListener('pageshow',function(){
    document.querySelectorAll('['+SENDING+']').forEach(function(f){f.removeAttribute(SENDING);});
  });

  // Writing.
  function field(c){return c.querySelector('.gp-composer-line>form'+(c.querySelector('[data-gp-note]:checked')?'[data-note]':':not([data-note])')+' textarea');}
  function changed(f){f.dispatchEvent(new Event('input',{bubbles:true}));}
  function turnOn(id){
    var i=document.getElementById(id);
    if(!i||i.disabled) return null;
    if(!i.checked){i.checked=true;i.dispatchEvent(new Event('change',{bubbles:true}));}
    return i.closest('.gp-composer');
  }
  document.addEventListener('keydown',function(e){
    var f=e.target;
    if(e.key!=='Enter'||!f.matches||!f.matches('textarea[data-gp-enter]')) return;
    if(e.isComposing||e.keyCode===229) return; // the Enter that picks a word in an input method
    var c=f.closest('.gp-composer'), mod=e.ctrlKey||e.metaKey;
    var letter=c&&!f.form.hasAttribute('data-note')&&c.querySelector('[data-gp-letter]:checked');
    if(!mod&&(e.shiftKey||letter||!keys.matches)) return;
    // Sent from another program: here a key only breaks the line.
    if(c&&!f.form.hasAttribute('data-note')&&c.querySelector('[data-gp-away]:checked')) return;
    e.preventDefault();
    if(!e.repeat&&f.value.trim()) press(f.form);
  });
  // checkVisibility() is missing in Safari before 17.4.
  function seen(el){return el.getClientRects().length>0;}
  // The button in sight, not the first of the form: a channel may have its own, with
  // its own address.
  function press(form){
    Array.prototype.find.call(form.querySelectorAll('[type=submit]'),function(b){return seen(b);}).click();
  }
  document.addEventListener('keydown',function(e){
    var i=e.target;
    if(e.key!=='Enter'||e.isComposing||e.keyCode===229||!i.matches||!i.matches('.gp-composer-subject input')) return;
    e.preventDefault();
    if(i.closest('.gp-composer').querySelector('[data-gp-away]:checked')) i.form.querySelector('textarea').focus();
    else if(!e.repeat) press(i.form);
  });
  // A press on a control of the composer leaves the caret in the field: the row of
  // controls is there only while the field is in use. So does a press in a sheet
  // opened from that row: the menu would move with it from under the pointer.
  document.addEventListener('mousedown',function(e){
    var t=e.target, c=t.closest('.gp-composer'), f=document.activeElement;
    if(!f||!f.matches('.gp-composer textarea')) return;
    if(c?c.contains(f)&&t.closest('button,label:not(.gp-composer-subject)'):t.closest('.gp-sheet')&&!t.closest('input,select,textarea,label')) e.preventDefault();
  });
  document.addEventListener('change',function(e){
    var i=e.target, c=i.closest&&i.closest('.gp-composer');
    if(!c||!i.matches('.gp-composer-channels input')) return;
    var p=c.querySelector('[data-gp-chosen]'), to=p&&p.getAttribute('data-gp-chosen'), name=i.parentNode.textContent.trim();
    if(p) p.firstElementChild.textContent=to?to+' · '+name:name;
    var hint=i.getAttribute('data-gp-placeholder');
    if(hint) c.querySelector('form:not([data-note]) textarea').placeholder=hint;
  });
  // A press on a channel, or Enter or Space, chooses it and closes the sheet. The
  // arrow keys only move through the channels; their click has no detail.
  document.addEventListener('click',function(e){
    var l=e.detail&&e.target.closest('.gp-composer-channels label');
    if(l&&!l.control.disabled) closeSheet(l);
  });
  document.addEventListener('keydown',function(e){
    if((e.key!=='Enter'&&e.key!==' ')||!e.target.matches('.gp-composer-channels:popover-open input')) return;
    e.preventDefault();
    turnOn(e.target.id);
    closeSheet(e.target);
  });
  document.addEventListener('click',function(e){
    var b=e.target.closest('[data-gp-insert],[data-gp-check]');
    if(!b) return;
    var f, id=b.getAttribute('data-gp-insert');
    if(id===null){
      var c=turnOn(b.getAttribute('data-gp-check'));
      if(!c) return;
      f=field(c);
    }else{
      f=document.getElementById(id);
      if(!f) return; // no field on this page: the link does it on the server
      var home=f.closest('.gp-composer'), on=home&&home.querySelector('[data-gp-note]:checked');
      if(on){
        var back=home.querySelector('.gp-composer-noting [data-gp-check]');
        if(back) turnOn(back.getAttribute('data-gp-check')); else on.checked=false;
      }
      // Nothing chosen yet, or a channel without a field: take the first that has one.
      if(home&&!seen(f)){
        var way=home.querySelector('[data-gp-way]:not([data-gp-blocked],:disabled)');
        if(!way) return;
        turnOn(way.id);
      }
      // After the caret and never over a selection: a draft is not lost.
      var at=f.selectionEnd||f.value.length, text=b.getAttribute('data-gp-text');
      if(at&&!/\s/.test(f.value[at-1])) text=' '+text;
      if(at<f.value.length&&!/\s/.test(f.value[at])) text+=' ';
      f.setRangeText(text,at,at,'end');
      new URLSearchParams(b.getAttribute('data-gp-with')||'').forEach(function(v,k){
        var h=f.form.elements[k];
        if(h&&h.type==='hidden'){h.value=v;h.setAttribute('data-gp-filled','');}
      });
      changed(f);
    }
    e.preventDefault();
    closeSheet(b);
    if(b.closest('[data-gp-pane]')) leavePane(f);
    else if(b.closest('.gp-split-aside')&&asideOpen()) returnToMain(f);
    else (seen(f)?f:document.getElementById(b.getAttribute('data-gp-check'))||f).focus();
  });
  function returnToMain(f){
    window.addEventListener('hashchange',function(){f.focus();},{once:true});
    closeAside();
  }
  // The link to another program takes along what is typed. A mail client reads "+" as
  // a plus and wants both characters of a line's end.
  document.addEventListener('click',function(e){
    var a=e.target.closest('a[data-gp-carry]');
    if(!a) return;
    var f=document.getElementById(a.getAttribute('data-gp-carry')), v=f?f.value.trim():'', to=a.getAttribute('data-gp-base');
    if(to===null){ to=a.getAttribute('href'); a.setAttribute('data-gp-base',to); }
    if(/^mailto:/i.test(to)) v=v.replace(/\r?\n/g,'\r\n');
    a.setAttribute('href',v?to+(to.indexOf('?')<0?'?':'&')+a.getAttribute('data-gp-param')+'='+encodeURIComponent(v):to);
  },true);
  document.addEventListener('input',function(e){
    var f=e.target;
    if(!f.matches('textarea[data-gp-enter]')||f.value.trim()) return;
    f.form.querySelectorAll('[data-gp-filled]').forEach(function(h){h.value='';h.removeAttribute('data-gp-filled');});
  });
})();

// The chips of a list keep their order, so on a phone the chosen one may stand outside
// its scrolling line. Only the line moves, never the page.
(function(){
  function show(){
    document.querySelectorAll('.filter-group').forEach(function(line){
      var chip=line.scrollWidth>line.clientWidth&&line.querySelector('input:checked+.filter-chip,a.filter-chip.active');
      if(!chip) return;
      var l=line.getBoundingClientRect(), c=chip.getBoundingClientRect();
      line.scrollLeft+=c.left+c.width/2-l.left-l.width/2;
    });
  }
  show();
  document.addEventListener('htmx:afterSettle',show);
  document.addEventListener('htmx:historyRestore',show);
})();

// components.Lookup: an editable combobox with a list (WAI-ARIA APG). The focus stays in
// the field and aria-activedescendant names the record the arrows are on. Without this
// the records are radio buttons, so here those of the list are switched off.
(function(){
  function box(el){return el&&el.closest?el.closest('[data-gp-lookup]'):null;}
  function field(b){return b.querySelector('[data-gp-typed]');}
  function found(b){return b.querySelector('.gp-lookup-found');}
  function options(b){return Array.from(found(b).querySelectorAll('li'));}
  function chosen(b){return b.querySelector('.gp-lookup-chosen');}
  function say(b,text){b.querySelector('[role=status]').textContent=text||'';}
  // Text without a choice does not leave the form, and the browser says why.
  function check(b){
    var f=field(b), has=!chosen(b).hidden;
    f.hidden=has;
    f.required=!has&&b.hasAttribute('data-gp-required');
    f.setCustomValidity(!has&&f.value.trim()?b.getAttribute('data-gp-unchosen'):'');
  }
  function mark(b,li){
    options(b).forEach(function(o){o.setAttribute('aria-selected',String(o===li));});
    if(li){ field(b).setAttribute('aria-activedescendant',li.id); li.scrollIntoView({block:'nearest'}); }
    else field(b).removeAttribute('aria-activedescendant');
  }
  function show(b,on){
    var f=field(b), l=found(b), sheet=b.closest('.gp-sheet'), foot=sheet&&sheet.querySelector('.gp-form-foot'), vv=window.visualViewport;
    on=on&&!f.hidden&&l.childElementCount>0;
    b.toggleAttribute('data-gp-open',on);
    f.setAttribute('aria-expanded',String(on&&options(b).length>0));
    if(!on) return mark(b,null);
    // The list pushes down what follows. Where it does not fit over the keyboard or the
    // foot of a sheet, the field goes to the top.
    var end=vv?vv.offsetTop+vv.height:window.innerHeight;
    if(foot) end=Math.min(end,foot.getBoundingClientRect().top);
    if(l.getBoundingClientRect().bottom>end) b.scrollIntoView({block:'start'});
  }
  function ready(b){
    var f=field(b), ul=found(b).querySelector('ul');
    b.setAttribute('data-gp-on','');
    f.setAttribute('role','combobox'); f.setAttribute('aria-autocomplete','list');
    if(!f.hasAttribute('aria-expanded')) f.setAttribute('aria-expanded','false');
    if(ul){
      ul.id=f.id+'-list'; ul.setAttribute('role','listbox'); ul.setAttribute('aria-label',b.getAttribute('aria-label'));
      f.setAttribute('aria-controls',ul.id);
    }else f.removeAttribute('aria-controls');
    options(b).forEach(function(o,i){
      o.id=f.id+'-'+i; o.setAttribute('role','option'); o.setAttribute('aria-selected','false');
      o.querySelectorAll('input').forEach(function(r){r.disabled=true;});
    });
    check(b);
  }
  function all(){document.querySelectorAll('[data-gp-lookup]').forEach(function(b){ if(b.hasAttribute('data-gp-on')) check(b); else { b.gpText=field(b).value; ready(b); } });}
  // For a page that follows the choice, such as a summary: hx-trigger="change".
  function tell(b){chosen(b).querySelector('input').dispatchEvent(new Event('change',{bubbles:true}));}
  function choose(b,li){
    var c=chosen(b), r=c.querySelector('input'), detail=li.querySelector('small');
    r.value=li.getAttribute('data-gp-value'); r.disabled=false; r.checked=true;
    c.querySelector('span').textContent=li.querySelector('span').textContent;
    c.querySelector('small').textContent=detail?detail.textContent:'';
    show(b,false); say(b); b.gpChosen=Date.now();
    c.hidden=false; field(b).value=''; check(b);
    c.querySelector('button').focus();
    tell(b);
  }
  function clear(b){
    var c=chosen(b), r=c.querySelector('input'), f=field(b);
    c.hidden=true; r.checked=false; r.disabled=true; r.value='';
    check(b); f.focus(); htmx.trigger(f,'gp-ask'); tell(b);
  }
  // A list that closes under a press would move the pressed button away, so it closes
  // when the press is over.
  var held=false;
  function closeOthers(){
    document.querySelectorAll('[data-gp-lookup][data-gp-open]').forEach(function(b){ if(!b.contains(document.activeElement)) show(b,false); });
  }
  document.addEventListener('pointerdown',function(){held=true;},true);
  ['pointerup','pointercancel'].forEach(function(name){
    document.addEventListener(name,function(){setTimeout(function(){ held=false; closeOthers(); },50);},true);
  });
  document.addEventListener('focusout',function(e){
    if(box(e.target)) setTimeout(function(){ if(!held) closeOthers(); });
  });
  document.addEventListener('focusin',function(e){ if(e.target.matches('[data-gp-typed]')) show(box(e.target),true); });
  // A press on a record leaves the focus, and the keyboard of a phone, where it is.
  document.addEventListener('mousedown',function(e){ if(e.target.closest('[data-gp-on] .gp-lookup-found li')) e.preventDefault(); });
  document.addEventListener('click',function(e){
    var b=box(e.target), li=b&&e.target.closest('.gp-lookup-found li');
    if(!b) return;
    if(li){ e.preventDefault(); choose(b,li); }
    else if(e.target.closest('.gp-lookup-chosen button')) clear(b);
    else if(e.target===field(b)) show(b,true);
  });
  document.addEventListener('input',function(e){
    if(!e.target.matches('[data-gp-typed]')) return;
    var b=box(e.target);
    mark(b,null); say(b); check(b);
  });
  // A list belongs to the text it answers: after more typing the arrows wait for the
  // next one.
  function fresh(b){return b.gpText===field(b).value;}
  document.addEventListener('keydown',function(e){
    var c=e.key==='Enter'&&box(e.target);
    // The Enter that chose, held or pressed twice, does not take the choice back.
    if(c&&e.target.closest('.gp-lookup-chosen')&&(e.repeat||Date.now()-c.gpChosen<500)) e.preventDefault();
    if(!e.target.matches||!e.target.matches('[data-gp-typed]')||e.isComposing||e.keyCode===229) return;
    var b=box(e.target), open=b.hasAttribute('data-gp-open'), os=options(b), at=os.findIndex(function(o){return o.getAttribute('aria-selected')==='true';});
    if(e.key==='ArrowDown'||e.key==='ArrowUp'){
      e.preventDefault();
      if(!open) show(b,true);
      if(os.length&&!e.altKey&&fresh(b)) mark(b,os[e.key==='ArrowDown'?(at+1)%os.length:(at<1?os.length:at)-1]);
    }else if(e.key==='Enter'&&(at>=0||e.target.value.trim())){
      e.preventDefault();
      if(at>=0) choose(b,os[at]); else show(b,true);
    }else if(e.key==='Escape'&&open){
      e.preventDefault(); e.stopPropagation(); show(b,false);
    }
  });
  document.addEventListener('htmx:afterSwap',function(e){
    all();
    if(!e.target.matches||!e.target.matches('.gp-lookup-found')) return;
    var b=box(e.target);
    b.gpText=e.detail.requestConfig.parameters[field(b).name];
    ready(b); mark(b,null);
    if(document.activeElement!==field(b)) return;
    var ul=found(b).querySelector('ul');
    show(b,true); say(b,ul&&ul.getAttribute('data-gp-says'));
  });
  ['htmx:oobAfterSwap','htmx:historyRestore'].forEach(function(name){document.addEventListener(name,all);});
  // No answer is said in the list. After an ended session htmx would go to the login page
  // and take the form along; it can be sent after signing in beside it.
  function failed(e){
    var f=e.detail.elt, b=f.matches('[data-gp-typed]')&&box(f), x=e.detail.xhr, to=x&&x.status===401&&x.getResponseHeader('HX-Redirect');
    if(!b) return;
    var p=document.createElement('p'), a=document.createElement('a');
    p.className='gp-lookup-note'; p.textContent=b.getAttribute(to?'data-gp-signed-out':'data-gp-failed');
    if(to){
      a.href=to; a.target='_blank'; a.rel='noopener'; a.textContent=b.getAttribute('data-gp-sign-in');
      p.append(' ',a);
      if(f.form) f.form.gpStale=true;
    }
    found(b).replaceChildren(p); f.removeAttribute('aria-controls');
    show(b,document.activeElement===f); say(b,p.textContent);
  }
  document.addEventListener('htmx:beforeOnLoad',function(e){
    if(e.detail.xhr.status===401&&e.detail.elt.matches('[data-gp-typed]')){ e.preventDefault(); failed(e); }
  });
  ['htmx:responseError','htmx:sendError','htmx:timeout'].forEach(function(name){document.addEventListener(name,failed);});
  // An on-screen keyboard covers a sheet instead of shrinking it (iOS), so a sheet stands
  // on it; a pinch zoom is not a keyboard.
  var vv=window.visualViewport;
  function lift(){
    var kb=vv.scale<1.05?Math.round(window.innerHeight-vv.offsetTop-vv.height):0;
    if(kb>80) document.documentElement.style.setProperty('--gp-kb',kb+'px'); else document.documentElement.style.removeProperty('--gp-kb');
  }
  if(vv){ vv.addEventListener('resize',lift); vv.addEventListener('scroll',lift); }
  all();
})();
