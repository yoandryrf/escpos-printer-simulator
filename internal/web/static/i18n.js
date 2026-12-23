'use strict';

const I18N = {
  en: {
    help: 'Help', helpTitle: 'How PrinterSim works', close: 'Close', language: 'Language',
    tagline: 'Network printer simulator', theme: 'Theme', themeAuto: 'Auto', themeLight: 'Light theme', themeDark: 'Dark theme',
    showPrinters: 'Show printers', hidePrinters: 'Hide printers', jobDetail: 'Job detail', seeFull: 'See full',
    newBadge: 'New', newTicketOn: 'New ticket on {p}', newTickets: '{n} new tickets', newTicketOne: '1 new ticket', view: 'View',
    client: 'Client', bytes: 'Size', duration: 'Duration', endReason: 'Ended by', offline: 'Offline',
    connecting: 'connecting…', live: 'live', reconnecting: 'reconnecting…', error: 'error',
    show: 'Show', allPrinters: 'all printers', printers: 'Printers', jobs: 'Jobs',
    noJobs: 'No jobs yet. Send ESC/POS data to a printer port, or try it now:', printTest: 'Print test ticket',
    printFile: 'Print file', dropToPrint: 'Drop to print on {p}',
    reprint: 'Print again on', reprintOn: 'Printer',
    search: 'Search tickets…', noResults: 'No ticket contains “{q}”.',
    listening: 'listening', notListening: 'not listening', queue: 'queue',
    stateLegend: 'State', failureLegend: 'Network failure', connectionsLegend: 'Connections',
    online: 'Online', cover_open: 'Cover open', paper_near_end: 'Paper near end', paper_out: 'Paper out', drawer_open: 'Drawer open',
    errorLabel: 'Error', err_none: 'none', err_recoverable: 'recoverable', err_unrecoverable: 'unrecoverable',
    mode: 'Mode', mode_none: 'none', mode_refuse: 'refuse', mode_blackhole: 'blackhole', mode_hang: 'hang',
    mode_slow: 'slow', mode_drop: 'drop', mode_delay: 'delay',
    bytes_per_sec: 'Bytes/s', after_bytes: 'After bytes', ms: 'Delay ms',
    blackholeHint: 'Blackhole needs the OS firewall. Run:', copy: 'Copy',
    whenBusy: 'When busy', busy_queue: 'queue', busy_refuse: 'refuse', idleTimeout: 'Idle timeout', clearJobs: 'Clear jobs',
    st_printed: 'printed', st_held: 'held', st_aborted: 'aborted', st_receiving: 'receiving',
    end_eof: 'eof', end_idle_timeout: 'idle timeout', end_reset: 'reset', end_drop: 'drop', end_closed: 'closed', end_too_large: 'too large',
    drawerKick: 'Drawer kick', beep: 'Beep', warnings: 'warnings', warningsTitle: 'Warnings',
    previewWidth: 'Preview on', receipt: 'Receipt', commands: 'Commands', text: 'Text', receiving: 'Receiving…',
    offset: 'Offset', hex: 'Hex', command: 'Command',
  },
  es: {
    help: 'Ayuda', helpTitle: 'Cómo funciona PrinterSim', close: 'Cerrar', language: 'Idioma',
    tagline: 'Simulador de impresoras de red', theme: 'Tema', themeAuto: 'Auto', themeLight: 'Tema claro', themeDark: 'Tema oscuro',
    showPrinters: 'Mostrar impresoras', hidePrinters: 'Ocultar impresoras', jobDetail: 'Detalle del trabajo', seeFull: 'Ver completo',
    newBadge: 'Nuevo', newTicketOn: 'Nuevo ticket en {p}', newTickets: '{n} tickets nuevos', newTicketOne: '1 ticket nuevo', view: 'Ver',
    client: 'Cliente', bytes: 'Tamaño', duration: 'Duración', endReason: 'Terminó por', offline: 'Fuera de línea',
    connecting: 'conectando…', live: 'en vivo', reconnecting: 'reconectando…', error: 'error',
    show: 'Mostrar', allPrinters: 'todas las impresoras', printers: 'Impresoras', jobs: 'Trabajos',
    noJobs: 'Todavía no hay trabajos. Envía datos ESC/POS al puerto de una impresora, o pruébalo ahora:', printTest: 'Imprimir ticket de prueba',
    printFile: 'Imprimir archivo', dropToPrint: 'Suelta para imprimir en {p}',
    reprint: 'Imprimir otra vez en', reprintOn: 'Impresora',
    search: 'Buscar tickets…', noResults: 'Ningún ticket contiene «{q}».',
    listening: 'escuchando', notListening: 'sin escuchar', queue: 'cola',
    stateLegend: 'Estado', failureLegend: 'Fallo de red', connectionsLegend: 'Conexiones',
    online: 'En línea', cover_open: 'Tapa abierta', paper_near_end: 'Papel por acabarse', paper_out: 'Sin papel', drawer_open: 'Cajón abierto',
    errorLabel: 'Error', err_none: 'ninguno', err_recoverable: 'recuperable', err_unrecoverable: 'irrecuperable',
    mode: 'Modo', mode_none: 'ninguno', mode_refuse: 'rechazar', mode_blackhole: 'agujero negro', mode_hang: 'colgada',
    mode_slow: 'lenta', mode_drop: 'cortar', mode_delay: 'retraso',
    bytes_per_sec: 'Bytes/s', after_bytes: 'Tras bytes', ms: 'Retraso ms',
    blackholeHint: 'El modo agujero negro necesita el firewall del sistema. Ejecuta:', copy: 'Copiar',
    whenBusy: 'Si está ocupada', busy_queue: 'encolar', busy_refuse: 'rechazar', idleTimeout: 'Tiempo de inactividad', clearJobs: 'Borrar trabajos',
    st_printed: 'impreso', st_held: 'retenido', st_aborted: 'abortado', st_receiving: 'recibiendo',
    end_eof: 'cerrado por el cliente', end_idle_timeout: 'inactividad', end_reset: 'reset', end_drop: 'cortado', end_closed: 'cerrado', end_too_large: 'demasiado grande',
    drawerKick: 'Abrir cajón', beep: 'Pitido', warnings: 'avisos', warningsTitle: 'Avisos',
    previewWidth: 'Ver en papel de', receipt: 'Ticket', commands: 'Comandos', text: 'Texto', receiving: 'Recibiendo…',
    offset: 'Offset', hex: 'Hex', command: 'Comando',
  },
};

const HELP = {
  en: `
    <h3>What it is</h3>
    <p>PrinterSim acts like an Epson ESC/POS network printer. An app connects to <code>IP:port</code> (9100 by default), sends the ticket bytes and PrinterSim shows the receipt here.</p>
    <h3>How a ticket arrives</h3>
    <ol>
      <li>The client opens a TCP connection to the printer port.</li>
      <li>It sends ESC/POS bytes. PrinterSim answers status and model queries like a real printer.</li>
      <li>The job ends when the client closes the connection or sends nothing for the idle timeout.</li>
      <li>The job is saved in <code>./jobs/&lt;printer&gt;/</code> and appears on the wall.</li>
    </ol>
    <h3>Printers panel</h3>
    <p>The <b>☰</b> button shows or hides the printers panel. Each card shows a dot: green when the printer works normally, amber for a warning (paper near end, or a network failure mode that still accepts connections), red when it cannot print or does not accept connections; the label next to the name says why. Below: address, paper width and <b>queue</b> (connections waiting their turn). The sections open and close with a click.</p>
    <h4>State</h4>
    <p>Simulates the printer hardware. The client sees these values when it asks for status.</p>
    <ul>
      <li><b>Online</b>: off means the printer is offline.</li>
      <li><b>Cover open</b>: the cover is open. The printer goes offline.</li>
      <li><b>Paper near end</b>: warning only. It keeps printing.</li>
      <li><b>Paper out</b>: no paper. The printer goes offline.</li>
      <li><b>Drawer open</b>: the cash drawer sensor reports open.</li>
      <li><b>Error</b>: <i>recoverable</i> (the client can clear it) or <i>unrecoverable</i>. Both put the printer offline.</li>
    </ul>
    <p>When the printer is offline it still accepts data but does not print. The job stays <b>held</b> and becomes <b>printed</b> when the printer is back online.</p>
    <h4>Network failure</h4>
    <p>Simulates network problems, to test how the client reacts.</p>
    <ul>
      <li><b>none</b>: normal printer.</li>
      <li><b>refuse</b>: the port is closed. The client gets <i>connection refused</i>.</li>
      <li><b>blackhole</b>: the client gets a connect timeout. Needs a firewall rule; the card shows the command.</li>
      <li><b>hang</b>: accepts the connection but reads nothing. The client blocks while sending.</li>
      <li><b>slow</b>: reads only <i>Bytes/s</i> bytes per second.</li>
      <li><b>drop</b>: cuts the connection after <i>After bytes</i> bytes. The job is saved as <b>aborted</b>.</li>
      <li><b>delay</b>: waits <i>Delay ms</i> before it starts reading and answering.</li>
    </ul>
    <h4>Connections</h4>
    <ul>
      <li><b>When busy</b>: what happens if a new connection arrives while a job is printing. <i>queue</i> makes it wait; <i>refuse</i> rejects it.</li>
      <li><b>Idle timeout</b>: seconds without data that end a job (for example <code>5s</code>).</li>
    </ul>
    <h4>Buttons</h4>
    <ul>
      <li><b>Print test ticket</b>: sends a sample ticket to the printer port, like any app. State and network failures apply to it.</li>
      <li><b>Print file</b>: prints a file of raw ESC/POS data, such as a <code>.bin</code> downloaded from a ticket. It can also be the file that stores a logo in the printer. You can also drop files on the page or on a printer card.</li>
      <li><b>Clear jobs</b>: deletes all saved jobs of this printer.</li>
    </ul>
    <h3>Tickets</h3>
    <p>Every job appears on the wall, newest first. Long tickets are cut with <b>See full</b>; click a ticket (or press Enter) to open it in the detail panel, with the full receipt, its commands and its text. <b>Esc</b> or <b>✕</b> closes it.</p>
    <ul>
      <li><b>Status</b>: <i>printed</i>, <i>held</i> (printer offline), <i>aborted</i> (connection cut) or <i>receiving</i>.</li>
      <li><b>Badges</b>: <i>Drawer kick</i> (the ticket opens the cash drawer), <i>Beep</i>, number of warnings.</li>
      <li><b>Data</b>: time, client IP:port, size, duration and how it ended (<i>eof</i> = the client closed the connection, <i>idle timeout</i>, <i>reset</i>, <i>drop</i>, <i>too large</i>).</li>
      <li><b>Receipt</b>: the ticket drawn at real paper width.</li>
      <li><b>Commands</b>: every ESC/POS command decoded, with offset and hex, next to the raw bytes.</li>
      <li><b>Text</b>: plain text of the ticket.</li>
      <li><b>Preview on</b>: shows the same ticket on 58 or 80 mm paper: receipt, text, warnings and <b>.png</b>. It does not print again or change the printer.</li>
      <li><b>.bin / .png</b>: download the raw bytes or the image.</li>
      <li><b>Print again on</b>: sends the same ticket to the printer you pick.</li>
      <li><b>Warnings</b>: commands that are unknown or not emulated, and images or codes that do not fit on the paper. The rest of the ticket still prints.</li>
    </ul>
    <h3>Top bar</h3>
    <ul>
      <li><b>live / reconnecting</b>: connection of this page to PrinterSim. The wall updates by itself.</li>
      <li><b>Search tickets</b>: shows only the tickets whose text contains what you type, including old ones no longer on the wall. Accents and capitals do not matter.</li>
      <li><b>Show</b>: filters the jobs by printer.</li>
      <li><b>Auto / ☀ / ☾</b>: theme. Auto follows your system; the choice is remembered.</li>
    </ul>
    <h3>Automated tests</h3>
    <p>Everything here is also available in the REST API on this same port, for example <code>GET /api/printers/{name}/jobs/wait?count=1</code>. See the README.</p>`,
  es: `
    <h3>Qué es</h3>
    <p>PrinterSim se comporta como una impresora de red Epson ESC/POS. El cliente se conecta a <code>IP:puerto</code> (9100 por defecto), envía los bytes del ticket y PrinterSim muestra el ticket aquí.</p>
    <h3>Cómo llega un ticket</h3>
    <ol>
      <li>El cliente abre una conexión TCP al puerto de la impresora.</li>
      <li>Envía bytes ESC/POS. PrinterSim responde las consultas de estado y modelo como una impresora real.</li>
      <li>El trabajo termina cuando el cliente cierra la conexión o no envía nada durante el tiempo de inactividad.</li>
      <li>El trabajo se guarda en <code>./jobs/&lt;impresora&gt;/</code> y aparece en el muro.</li>
    </ol>
    <h3>Panel de impresoras</h3>
    <p>El botón <b>☰</b> muestra u oculta el panel de impresoras. Cada tarjeta tiene un punto: verde si la impresora funciona normal, ámbar si hay un aviso (papel por acabarse, o un fallo de red que aún acepta conexiones), rojo si no puede imprimir o no acepta conexiones; la etiqueta junto al nombre dice por qué. Debajo: dirección, ancho del papel y <b>cola</b> (conexiones esperando su turno). Los bloques se abren y cierran con un clic.</p>
    <h4>Estado</h4>
    <p>Simula el hardware de la impresora. El cliente ve estos valores cuando pregunta el estado.</p>
    <ul>
      <li><b>En línea</b>: si está desmarcado, la impresora está fuera de línea.</li>
      <li><b>Tapa abierta</b>: la tapa está abierta. La impresora queda fuera de línea.</li>
      <li><b>Papel por acabarse</b>: solo es un aviso. Sigue imprimiendo.</li>
      <li><b>Sin papel</b>: no hay papel. La impresora queda fuera de línea.</li>
      <li><b>Cajón abierto</b>: el sensor del cajón de dinero indica que está abierto.</li>
      <li><b>Error</b>: <i>recuperable</i> (el cliente lo puede limpiar) o <i>irrecuperable</i>. Los dos ponen la impresora fuera de línea.</li>
    </ul>
    <p>Fuera de línea, la impresora acepta los datos pero no imprime. El trabajo queda <b>retenido</b> y pasa a <b>impreso</b> cuando la impresora vuelve a estar en línea.</p>
    <h4>Fallo de red</h4>
    <p>Simula problemas de red, para probar cómo reacciona el cliente.</p>
    <ul>
      <li><b>ninguno</b>: impresora normal.</li>
      <li><b>rechazar</b>: el puerto está cerrado. El cliente recibe <i>connection refused</i>.</li>
      <li><b>agujero negro</b>: el cliente recibe un timeout al conectar. Necesita una regla de firewall; la tarjeta muestra el comando.</li>
      <li><b>colgada</b>: acepta la conexión pero no lee nada. El cliente se bloquea al enviar.</li>
      <li><b>lenta</b>: lee solo <i>Bytes/s</i> bytes por segundo.</li>
      <li><b>cortar</b>: corta la conexión después de <i>Tras bytes</i> bytes. El trabajo se guarda como <b>abortado</b>.</li>
      <li><b>retraso</b>: espera <i>Retraso ms</i> antes de empezar a leer y responder.</li>
    </ul>
    <h4>Conexiones</h4>
    <ul>
      <li><b>Si está ocupada</b>: qué pasa si llega una conexión nueva mientras se imprime un trabajo. <i>encolar</i> la hace esperar; <i>rechazar</i> la rechaza.</li>
      <li><b>Tiempo de inactividad</b>: segundos sin datos que terminan un trabajo (por ejemplo <code>5s</code>).</li>
    </ul>
    <h4>Botones</h4>
    <ul>
      <li><b>Imprimir ticket de prueba</b>: envía un ticket de ejemplo al puerto de la impresora, como cualquier programa. El estado y los fallos de red también le afectan.</li>
      <li><b>Imprimir archivo</b>: imprime un archivo con datos ESC/POS, como el <code>.bin</code> descargado de un ticket. También puede ser el archivo que graba un logo en la impresora. También puedes soltar archivos en la página o en la tarjeta de una impresora.</li>
      <li><b>Borrar trabajos</b>: borra todos los trabajos guardados de esta impresora.</li>
    </ul>
    <h3>Tickets</h3>
    <p>Cada trabajo aparece en el muro, el más nuevo primero. Los tickets largos se cortan con <b>Ver completo</b>; haz clic en un ticket (o pulsa Enter) para abrirlo en el panel de detalle, con el ticket entero, sus comandos y su texto. <b>Esc</b> o <b>✕</b> lo cierran.</p>
    <ul>
      <li><b>Estado</b>: <i>impreso</i>, <i>retenido</i> (impresora fuera de línea), <i>abortado</i> (conexión cortada) o <i>recibiendo</i>.</li>
      <li><b>Etiquetas</b>: <i>Abrir cajón</i> (el ticket abre el cajón de dinero), <i>Pitido</i>, cantidad de avisos.</li>
      <li><b>Datos</b>: hora, IP:puerto del cliente, tamaño, duración y cómo terminó (<i>cerrado por el cliente</i>, <i>inactividad</i>, <i>reset</i>, <i>cortado</i>, <i>demasiado grande</i>).</li>
      <li><b>Ticket</b>: el ticket dibujado al ancho real del papel.</li>
      <li><b>Comandos</b>: cada comando ESC/POS decodificado, con offset y hex, junto a los bytes originales.</li>
      <li><b>Texto</b>: el texto plano del ticket.</li>
      <li><b>Ver en papel de</b>: muestra el mismo ticket en papel de 58 u 80 mm: ticket, texto, avisos y <b>.png</b>. No imprime otra vez ni cambia la impresora.</li>
      <li><b>.bin / .png</b>: descarga los bytes originales o la imagen.</li>
      <li><b>Imprimir otra vez en</b>: envía el mismo ticket a la impresora que elijas.</li>
      <li><b>Avisos</b>: comandos desconocidos o no emulados, e imágenes o códigos que no caben en el papel. El resto del ticket se imprime igual.</li>
    </ul>
    <h3>Barra superior</h3>
    <ul>
      <li><b>en vivo / reconectando</b>: conexión de esta página con PrinterSim. El muro se actualiza solo.</li>
      <li><b>Buscar tickets</b>: muestra solo los tickets cuyo texto contiene lo que escribes, incluidos los antiguos que ya no están en el muro. No importan los acentos ni las mayúsculas.</li>
      <li><b>Mostrar</b>: filtra los trabajos por impresora.</li>
      <li><b>Auto / ☀ / ☾</b>: tema. Auto sigue al sistema; la elección se recuerda.</li>
    </ul>
    <h3>Tests automáticos</h3>
    <p>Todo lo de esta página también está en la API REST en este mismo puerto, por ejemplo <code>GET /api/printers/{name}/jobs/wait?count=1</code>. Ver el README.</p>`,
};

/** Returns the saved UI language, else the browser language when it is Spanish, else English. */
function initialLang() {
  try {
    const saved = localStorage.getItem('lang');
    if (saved in I18N) return saved;
  } catch { /* storage blocked */ }
  return navigator.language.startsWith('es') ? 'es' : 'en';
}

let lang = initialLang();

/** Returns the text for key in the current language; falls back to English, then to the key. */
const t = (key) => I18N[lang][key] ?? I18N.en[key] ?? key;

/** Switches the UI language, remembers it and refreshes static texts. */
function setLang(next) {
  lang = next;
  try { localStorage.setItem('lang', next); } catch { /* storage blocked */ }
  applyStaticTexts();
}

/** Fills elements marked with data-i18n / data-i18n-aria / data-i18n-title / data-i18n-placeholder, and the help body. */
function applyStaticTexts() {
  document.documentElement.lang = lang;
  document.querySelectorAll('[data-i18n]').forEach((el) => { el.textContent = t(el.dataset.i18n); });
  document.querySelectorAll('[data-i18n-aria]').forEach((el) => el.setAttribute('aria-label', t(el.dataset.i18nAria)));
  document.querySelectorAll('[data-i18n-title]').forEach((el) => el.setAttribute('title', t(el.dataset.i18nTitle)));
  document.querySelectorAll('[data-i18n-placeholder]').forEach((el) => { el.placeholder = t(el.dataset.i18nPlaceholder); });
  document.getElementById('help-body').innerHTML = HELP[lang];
}
