// Login page: the password eye toggle. Moved out of an inline <script> so the
// page runs no inline script (CSP script-src 'self'); behaviour is unchanged.
(function(){
	var btn=document.getElementById('pw-toggle');
	if(!btn){return;}
	var inp=document.getElementById('password');
	var eye=btn.querySelector('.pw-eye');
	var off=btn.querySelector('.pw-eye-off');
	btn.addEventListener('click',function(){
		var show=inp.type==='password';
		inp.type=show?'text':'password';
		btn.setAttribute('aria-pressed',show?'true':'false');
		btn.setAttribute('aria-label',btn.getAttribute(show?'data-label-hide':'data-label-show'));
		if(eye){eye.hidden=show;}
		if(off){off.hidden=!show;}
	});
})();
