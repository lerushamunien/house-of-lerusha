/* ============================================================
   House of Lerusha — Shared Theme Script
   Include once, near the end of <body>, on every page:
     <script src="web/js/theme.js"></script>

   It looks for these placeholder elements and fills them in:
     <div class="mehndi-bg" data-lerusha-mehndi></div>
     <div class="garland-toran" data-lerusha-garland></div>

   Keeps the big repeated SVG markup in one place instead of
   pasted into every HTML file.
   ============================================================ */

(function() {
    var MEHNDI_SVG = '<svg viewBox="0 0 800 900" xmlns="http://www.w3.org/2000/svg" preserveAspectRatio="xMidYMid slice">' +
        '<defs><pattern id="lerusha-mehndi-tile" x="0" y="0" width="400" height="400" patternUnits="userSpaceOnUse">' +
        '<g fill="none" stroke="#c8960c" stroke-opacity="0.1" stroke-width="1">' +
        '<circle cx="200" cy="200" r="188"/><circle cx="200" cy="200" r="165"/>' +
        '<circle cx="200" cy="200" r="140"/><circle cx="200" cy="200" r="112"/>' +
        '<circle cx="200" cy="200" r="85"/><circle cx="200" cy="200" r="60"/>' +
        '<circle cx="200" cy="200" r="38"/><circle cx="200" cy="200" r="20"/>' +
        '<line x1="200" y1="12" x2="200" y2="388"/><line x1="12" y1="200" x2="388" y2="200"/>' +
        '<line x1="67" y1="67" x2="333" y2="333"/><line x1="333" y1="67" x2="67" y2="333"/>' +
        '<path d="M200 12 C235 75 235 115 200 200 C165 115 165 75 200 12Z"/>' +
        '<path d="M200 388 C235 325 235 285 200 200 C165 285 165 325 200 388Z"/>' +
        '<path d="M12 200 C75 235 115 235 200 200 C115 165 75 165 12 200Z"/>' +
        '<path d="M388 200 C325 235 285 235 200 200 C285 165 325 165 388 200Z"/>' +
        '<path d="M67 67 C108 118 122 142 200 200 C142 122 118 108 67 67Z"/>' +
        '<path d="M333 67 C292 118 278 142 200 200 C258 122 282 108 333 67Z"/>' +
        '<path d="M67 333 C108 282 122 258 200 200 C142 278 118 292 67 333Z"/>' +
        '<path d="M333 333 C292 282 278 258 200 200 C258 278 282 292 333 333Z"/>' +
        '<ellipse cx="200" cy="52" rx="10" ry="22"/><ellipse cx="200" cy="348" rx="10" ry="22"/>' +
        '<ellipse cx="52" cy="200" rx="22" ry="10"/><ellipse cx="348" cy="200" rx="22" ry="10"/>' +
        '<circle cx="200" cy="200" r="5"/>' +
        '<circle cx="200" cy="28" r="4"/><circle cx="200" cy="372" r="4"/>' +
        '<circle cx="28" cy="200" r="4"/><circle cx="372" cy="200" r="4"/>' +
        '<circle cx="80" cy="80" r="3.5"/><circle cx="320" cy="80" r="3.5"/>' +
        '<circle cx="80" cy="320" r="3.5"/><circle cx="320" cy="320" r="3.5"/>' +
        '<circle cx="0" cy="0" r="60"/><circle cx="0" cy="0" r="42"/>' +
        '<circle cx="400" cy="0" r="60"/><circle cx="400" cy="0" r="42"/>' +
        '<circle cx="0" cy="400" r="60"/><circle cx="0" cy="400" r="42"/>' +
        '<circle cx="400" cy="400" r="60"/><circle cx="400" cy="400" r="42"/>' +
        '</g></pattern></defs>' +
        '<rect width="100%" height="100%" fill="url(#lerusha-mehndi-tile)"/></svg>';

    var GARLAND_SVG = '<svg viewBox="0 0 1600 110" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg">' +
        '<defs><pattern id="lerusha-garland-tile" x="0" y="0" width="200" height="110" patternUnits="userSpaceOnUse">' +
        '<path d="M0,8 Q100,82 200,8" fill="none" stroke="#8c5a26" stroke-width="2" opacity=".55"/>' +
        '<g transform="translate(0,10) rotate(15)">' +
        '<path d="M0,0 Q-6,14 0,26 Q6,14 0,0Z" fill="#7a9450"/>' +
        '<path d="M6,2 Q2,16 6,26 Q11,15 6,2Z" fill="#6a8143"/></g>' +
        '<g transform="translate(200,10) rotate(-15)">' +
        '<path d="M0,0 Q-6,14 0,26 Q6,14 0,0Z" fill="#7a9450"/>' +
        '<path d="M-6,2 Q-2,16 -6,26 Q-11,15 -6,2Z" fill="#6a8143"/></g>' +
        '<g transform="translate(50,46)">' +
        '<circle r="7" fill="#e9852b"/><circle cx="-5" cy="-3" r="4" fill="#f6c744"/>' +
        '<circle cx="5" cy="-3" r="4" fill="#f6c744"/><circle cx="0" cy="6" r="4" fill="#f6c744"/>' +
        '<circle r="2.6" fill="#b85a0e"/></g>' +
        '<g transform="translate(150,46)">' +
        '<circle r="7" fill="#e9852b"/><circle cx="-5" cy="-3" r="4" fill="#f6c744"/>' +
        '<circle cx="5" cy="-3" r="4" fill="#f6c744"/><circle cx="0" cy="6" r="4" fill="#f6c744"/>' +
        '<circle r="2.6" fill="#b85a0e"/></g>' +
        '<g transform="translate(100,80)">' +
        '<circle r="11" fill="#e9852b"/><circle cx="-8" cy="-4" r="6" fill="#f6c744"/>' +
        '<circle cx="8" cy="-4" r="6" fill="#f6c744"/><circle cx="-6" cy="7" r="6" fill="#f6c744"/>' +
        '<circle cx="6" cy="7" r="6" fill="#f6c744"/><circle cx="0" cy="-10" r="6" fill="#f6c744"/>' +
        '<circle r="4" fill="#b85a0e"/></g>' +
        '</pattern></defs>' +
        '<rect width="100%" height="100%" fill="url(#lerusha-garland-tile)"/></svg>';

    function inject() {
        document.querySelectorAll('[data-lerusha-mehndi]').forEach(function(el) {
            el.innerHTML = MEHNDI_SVG;
        });
        document.querySelectorAll('[data-lerusha-garland]').forEach(function(el) {
            el.innerHTML = GARLAND_SVG;
        });
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', inject);
    } else {
        inject();
    }
})();