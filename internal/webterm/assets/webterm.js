// AXiS/3K web terminal: calls the board from the browser.
// The WebSocket at /ws carries exactly what a telnet client would send and
// receive, so this file is a tiny telnet client: it answers the board's
// option negotiation, turns the board's CP437 bytes into text for xterm.js,
// and sends keys back. It talks only to the board it was loaded from.
(function () {
  'use strict';

  var IAC = 255, DONT = 254, DO = 253, WONT = 252, WILL = 251, SB = 250, SE = 240;
  var OPT_ECHO = 1, OPT_SGA = 3, OPT_TTYPE = 24, OPT_NAWS = 31, TTYPE_SEND = 1, TTYPE_IS = 0;
  var COLS = 80, ROWS = 25;

  // CP437 0x80..0xFF as Unicode.
  var HIGH = 'ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»' +
    '░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀' +
    'αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ';
  var toByte = {};
  for (var i = 0; i < 128; i++) { toByte[HIGH.charAt(i)] = 128 + i; }

  var el = document.getElementById('term');
  var status = document.getElementById('status');
  var again = document.getElementById('again');

  var term = new Terminal({
    cols: COLS, rows: ROWS, scrollback: 0, cursorBlink: true,
    fontFamily: '"Perfect DOS VGA 437","Lucida Console",Consolas,"DejaVu Sans Mono",monospace',
    fontSize: 16, lineHeight: 1, letterSpacing: 0, customGlyphs: true,
    allowProposedApi: false,
    theme: {
      background: '#000000', foreground: '#aaaaaa', cursor: '#aaaaaa',
      black: '#000000', red: '#aa0000', green: '#00aa00', yellow: '#aa5500',
      blue: '#0000aa', magenta: '#aa00aa', cyan: '#00aaaa', white: '#aaaaaa',
      brightBlack: '#555555', brightRed: '#ff5555', brightGreen: '#55ff55', brightYellow: '#ffff55',
      brightBlue: '#5555ff', brightMagenta: '#ff55ff', brightCyan: '#55ffff', brightWhite: '#ffffff'
    }
  });
  term.open(el);

  // Fit 80 columns in the window by font size.
  function fit() {
    var w = Math.min(window.innerWidth - 24, 1100);
    var size = Math.max(8, Math.min(20, Math.floor(w / (COLS * 0.6))));
    if (term.options.fontSize !== size) { term.options.fontSize = size; }
  }
  fit();
  window.addEventListener('resize', fit);

  var ws = null;
  var state = 0, sbOpt = -1, sbBuf = [];
  // states: 0 data, 1 IAC, 2 WILL, 3 WONT, 4 DO, 5 DONT, 6 SB, 7 SB-IAC

  function send(bytes) {
    if (ws && ws.readyState === WebSocket.OPEN) { ws.send(new Uint8Array(bytes)); }
  }

  function onDo(opt) {
    if (opt === OPT_NAWS) {
      send([IAC, WILL, OPT_NAWS, IAC, SB, OPT_NAWS, 0, COLS, 0, ROWS, IAC, SE]);
    } else if (opt === OPT_TTYPE || opt === OPT_SGA) {
      send([IAC, WILL, opt]);
    } else {
      send([IAC, WONT, opt]);
    }
  }

  function onWill(opt) {
    send([IAC, (opt === OPT_ECHO || opt === OPT_SGA) ? DO : DONT, opt]);
  }

  function onSub(opt, data) {
    if (opt === OPT_TTYPE && data[0] === TTYPE_SEND) {
      var name = 'ANSI', out = [IAC, SB, OPT_TTYPE, TTYPE_IS];
      for (var k = 0; k < name.length; k++) { out.push(name.charCodeAt(k)); }
      out.push(IAC, SE);
      send(out);
    }
  }

  function receive(bytes) {
    var text = '';
    for (var j = 0; j < bytes.length; j++) {
      var b = bytes[j];
      switch (state) {
        case 0:
          if (b === IAC) { state = 1; }
          else if (b < 128) { text += String.fromCharCode(b); }
          else { text += HIGH.charAt(b - 128); }
          break;
        case 1:
          if (b === IAC) { text += HIGH.charAt(127); state = 0; }
          else if (b === WILL) { state = 2; }
          else if (b === WONT) { state = 3; }
          else if (b === DO) { state = 4; }
          else if (b === DONT) { state = 5; }
          else if (b === SB) { state = 6; sbOpt = -1; sbBuf = []; }
          else { state = 0; }
          break;
        case 2: onWill(b); state = 0; break;
        case 3: state = 0; break;
        case 4: onDo(b); state = 0; break;
        case 5: state = 0; break;
        case 6:
          if (b === IAC) { state = 7; }
          else if (sbOpt < 0) { sbOpt = b; }
          else if (sbBuf.length < 64) { sbBuf.push(b); }
          break;
        case 7:
          if (b === SE) { onSub(sbOpt, sbBuf); state = 0; }
          else { if (sbBuf.length < 64) { sbBuf.push(b); } state = 6; }
          break;
      }
    }
    if (text) { term.write(text); }
  }

  term.onData(function (str) {
    var out = [];
    for (var k = 0; k < str.length; k++) {
      var c = str.charCodeAt(k), b;
      if (c < 128) { b = c; } else if (toByte[str.charAt(k)] !== undefined) { b = toByte[str.charAt(k)]; } else { continue; }
      out.push(b);
      if (b === IAC) { out.push(IAC); }
    }
    if (out.length) { send(out); }
  });

  function call() {
    again.hidden = true;
    status.textContent = 'connecting...';
    term.reset();
    state = 0;
    var url = (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws';
    ws = new WebSocket(url);
    ws.binaryType = 'arraybuffer';
    ws.onopen = function () { status.textContent = 'connected'; term.focus(); };
    ws.onmessage = function (ev) { receive(new Uint8Array(ev.data)); };
    ws.onclose = function () {
      status.textContent = 'disconnected';
      again.hidden = false;
      ws = null;
    };
  }

  again.addEventListener('click', call);
  call();
})();
