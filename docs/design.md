# printersim — Diseño

Fecha: 2026-10-06
Fuente de requisitos: la especificación original (en adelante "el prompt").

## 1. Objetivo y criterios de éxito

Impresora térmica de red ESC/POS virtual (clase Epson TM-T20/T88). Un cliente conectado a TCP 9100
no puede distinguirla de una impresora real. Sirve para probar cualquier programa que imprima, sin hardware.

Uso principal: probar programas que generan tickets ESC/POS y sus tests automáticos.

Éxito:
- Los 6610 tickets reales de prueba se procesan sin un solo crash, y los
  representativos se dibujan correctamente (verificado con golden files).
- Un cliente real (PHP `fsockopen`, `mike42/escpos-php`, Node `net`, Python `socket`) imprime,
  consulta estado y recibe el error de red correcto en cada modo de falla.
- Un test de PHPUnit/Jest/pytest puede esperar un ticket por la API y comprobar su texto.

## 2. Hallazgos en los tickets reales

Escaneo de los 6610 `.bin` (0.1–110 KB):
- Todos empiezan con ~40 bytes `0x00` antes de `ESC @`. El parser ignora `NUL` en el nivel superior.
- Comandos usados: `ESC @`, `ESC a`, `ESC E`, `ESC d`, `GS !`, `GS V`, `GS k` + `GS h`/`GS H`,
  `ESC p` (3163 tickets), `GS v 0`, `GS B`, `ESC {`, `ESC t` (1 ticket).
- `GS *` (definir imagen descargada) + `GS /` (imprimirla) en 3863 tickets. **No está en el prompt;
  se agrega como requisito.**
- No aparecen QR (`GS ( k`), `ESC *` ni `GS ( L`. Se implementan igual (el prompt los pide) y se
  prueban con fixtures generados.

## 3. Tecnología

- Go 1.27, sin CGO, un binario: `printersim`. Módulo Go: `github.com/yoandryrf/network-printer-simulator`.
- UI embebida con `embed`. HTML + JS + CSS sin paso de build ni framework.
- Dependencias (todas puro Go):
  - `golang.org/x/text/encoding/charmap` — code pages.
  - `golang.org/x/image` — fuente Go Mono (licencia BSD) y rasterizado de texto.
  - `gopkg.in/yaml.v3` — archivo de configuración.
  - `github.com/boombuler/barcode` — QR y códigos de barras 1D.
- Idioma: UI, README y mensajes en inglés (herramienta genérica, como el prompt). Este documento en español.

## 4. Paquetes

```
cmd/printersim/        main: flags + YAML, arranca impresoras, servidor web y salida de consola
internal/config/       parseo de flags (--printer repetible) y YAML; merge y validación
internal/escpos/       decoder incremental: bytes → []Op. Sin red, sin estado global
internal/render/       []Op → *image.Paletted (PNG) y texto plano
internal/printer/      Printer: listener TCP, cola de jobs, estado, fallas, respuestas de status, ASB
internal/jobstore/     persistencia en disco, índice en memoria, retención, espera de jobs
internal/web/          REST API, SSE, archivos estáticos embebidos
internal/web/static/   index.html, app.js, app.css
testdata/gen/          scripts PHP (mike42) y Python (python-escpos) que generan fixtures sintéticos
testdata/synthetic/    fixtures generados + goldens
```

Cada paquete se prueba por separado. `escpos` y `render` no conocen la red; `printer` no conoce HTTP.

## 5. Parser ESC/POS (`internal/escpos`)

### 5.1 Interfaz

```go
type Decoder struct { /* estado: buffer parcial, modo de texto, code page, imágenes descargadas, QR guardado, config de barcode */ }
func NewDecoder(opts Options) *Decoder
func (d *Decoder) Feed(p []byte) []Op   // consume comandos completos; guarda la cola incompleta
func (d *Decoder) Close() []Op          // fin de job: emite warning si queda un comando truncado
```

Es incremental porque las consultas de estado (`DLE EOT`, `GS I`, `GS r`) llegan a mitad de un job
y deben responderse al instante, no al cerrar el socket.

Cada `Op` lleva `Offset` y `Raw []byte` (sus bytes exactos) para la vista hex/comandos de la UI.

### 5.2 Ops

`Text{Runes, Style}`, `LineFeed`, `FeedLines{n}`, `FeedDots{n}`, `Init`, `SetJustify`,
`SetStyle` (bold, underline 0/1/2, double-strike, reverse, upside-down, font A/B, size w×h 1–8),
`SetLineSpacing`, `SetCodePage`, `SetIntlCharset`, `SetTabs`, `Tab`, `Cut{full|partial, feedDots}`,
`Raster{w, h, bits, scaleX, scaleY}`, `Barcode{type, data, height, moduleWidth, hriPos, hriFont}`,
`QR{data, model, moduleSize, ecLevel}`, `DrawerKick{pin, onMs, offMs}`, `Beep{times, ms}`,
`StatusQuery{kind, n}`, `ASBConfig{mask}`, `RealtimeRequest{n}`, `Unknown{reason}`.

### 5.3 Comandos soportados

| Grupo | Comandos |
|---|---|
| Control | `NUL` (ignorado), `LF`, `CR` (ignorado), `HT`, `ESC @`, `ESC D` (tabs) |
| Texto | `ESC !`, `ESC E`, `ESC -`, `ESC G`, `ESC M`, `GS !`, `GS B`, `ESC {`, `ESC a`, `ESC 2`, `ESC 3` |
| Caracteres | `ESC t` (0 CP437, 2 CP850, 16 WPC1252, 17 CP866, 18 CP852, 19 CP858), `ESC R` (0–12) |
| Avance | `ESC d`, `ESC J` |
| Corte | `GS V` m = 0, 1, 48, 49, 65 n, 66 n |
| Imágenes | `GS v 0`, `ESC *` (m = 0, 1, 32, 33), `GS *` + `GS /`, `GS ( L` fn 112 + fn 50 |
| Códigos | `GS k` (formas A 0–6 terminada en NUL y B 65–73 con longitud), `GS h`, `GS w`, `GS H`, `GS f` |
| QR | `GS ( k` cn = 49: fn 65 modelo, 67 tamaño, 69 nivel de error, 80 guardar, 81 imprimir |
| Eventos | `ESC p`, `ESC B`, `ESC ( A` |
| Estado | `DLE EOT n`, `DLE ENQ n`, `GS a n`, `GS I n`, `GS r n` |

Code page o charset `ESC R` no soportado: warning y se mantiene el anterior.

### 5.4 Robustez

- Tabla de comandos: `prefijo → handler`. El handler sabe cuántos bytes necesita. Si faltan bytes,
  devuelve "incompleto" y el decoder espera el próximo `Feed`.
- Comando conocido con parámetro no soportado (p. ej. `GS ( k` cn = 48 PDF417, `GS ( L` otras fn):
  se salta por su longitud declarada (`pL pH`) y se emite `Unknown` con warning.
- Comando `ESC x`/`GS x` desconocido: tabla de longitudes de familias conocidas; si no está, se
  saltan 2 bytes y se emite warning.
- Límites de tamaño en imágenes y datos (p. ej. raster ≤ 4096×65535 dots) para que bytes basura no
  provoquen asignaciones enormes.
- Nunca `panic`. Además, `Feed` recupera cualquier panic interno, lo convierte en warning y salta
  1 byte. Un fuzz test (`go test -fuzz`) lo verifica.

## 6. Render (`internal/render`)

### 6.1 Imagen

- Ancho real en dots: 80 mm = 576, 58 mm = 384. Blanco/negro (`image.Paletted`), 1 px = 1 dot.
- Fuente A: celda 12×24 (48 columnas en 80 mm, 32 en 58 mm). Fuente B: celda 9×17 (64 / 42 columnas).
  Go Mono escalada para que el avance sea exactamente 12 o 9 px.
- Tamaño `GS !` 1–8: el glifo se escala por vecino más cercano, como la impresora.
- Negrita: glifo dibujado dos veces con 1 px de desplazamiento. Subrayado 1 o 2 dots. Reverse:
  celda invertida. Upside-down: la línea se rota 180°.
- Justificación por línea. Ajuste de línea al llegar al número de columnas.
- Interlineado por defecto 30 dots; `ESC 2` / `ESC 3` lo cambian.
- Imágenes con escala; códigos de barras con `GS h`, `GS w`, texto HRI arriba/abajo; QR con
  tamaño de módulo y nivel de error.
- Corte: línea discontinua a todo el ancho con la etiqueta `CUT` o `PARTIAL CUT`.
- Eventos (cajón, beep): marca dibujada en el papel en su posición, p. ej. `[DRAWER KICK pin 2]`.
- La salida es determinista (Go puro), así que los PNG sirven como golden files.

### 6.2 Texto plano

Usado por la consola (`--console-render`), la API y los tests. Respeta columnas y justificación.
Elementos no textuales como marcadores: `[IMAGE 576x120]`, `[BARCODE CODE128 "123"]`,
`[QR "https://..."]`, `---- CUT ----`, `[DRAWER KICK pin 2]`, `[BEEP x3]`.

## 7. Impresora (`internal/printer`)

### 7.1 Conexiones y jobs

- Un listener TCP por impresora en `bind:port` (por defecto `0.0.0.0:9100`).
- Una conexión = un job. El job termina con EOF del cliente o tras `idle_timeout` sin datos (5 s).
- Un solo worker por impresora procesa un job a la vez.
- `busy_policy`:
  - `queue` (defecto): las conexiones nuevas se aceptan y esperan, sin leerse, a que el worker quede libre.
  - `refuse`: mientras hay un job activo, las nuevas conexiones se aceptan y se cierran con RST.
- Las respuestas de estado se escriben por el mismo socket del job.

### 7.2 Estado

Flags independientes, cambiables por UI/API en runtime:
`online`, `cover_open`, `paper_near_end`, `paper_out`, `drawer_open`,
`error` ∈ {`none`, `recoverable`, `unrecoverable`}.

Derivado: `offline = !online || cover_open || paper_out || error != none`.

Funciones puras (una por respuesta) que calculan bytes desde los flags, según la tabla de Epson:
- `DLE EOT 1` estado general (bit 2 cajón, bit 3 offline), `2` causa offline (bit 2 tapa,
  bit 5 sin papel, bit 6 error), `3` errores (bit 3 autocutter/recuperable, bit 5 irrecuperable,
  bit 6 auto-recuperable), `4` sensor de papel (bits 2–3 casi sin papel, bits 5–6 sin papel).
  Bits fijos 1 y 4 en 1 (base `0x12`).
- `GS r 1|49` sensor de papel, `GS r 2|50` cajón (1 byte, bit 4 = 0).
- `GS I`: n = 1, 2, 3 → 1 byte (model ID, type ID, versión). n = 65–69 → `0x5F` + texto + `NUL`
  (firmware, fabricante, modelo, serie...). Textos configurables por impresora.
- `GS a n`: habilita ASB según la máscara. Al habilitar se envían los 4 bytes de ASB enseguida;
  después, en cada cambio de un flag cubierto por la máscara, mientras haya un job conectado.
- `DLE ENQ 1|2`: recuperación de error recuperable (2 además descarta el buffer). Un Epson real no
  responde nada; aquí tampoco (diferencia con el prompt, que pide respuesta).

Mientras está offline: los comandos de tiempo real (`DLE EOT`, `DLE ENQ`) siguen respondiendo.
El resto se acepta y se guarda en el job, que queda `held`. Cuando el estado vuelve a normal, el
job pasa a `printed`. Si el job ya cerró y nunca se imprimió, queda `held` en el historial con su
contenido, y se marca `printed` al recuperar el estado.

Cajón: `ESC p` produce un evento. El sensor `drawer_open` solo cambia por UI/API.

### 7.3 Modos de falla

Un modo activo por impresora, con parámetros; se cambia en runtime.

| Modo | Implementación | Error en el cliente |
|---|---|---|
| `none` | normal | — |
| `refuse` | cierra el listener | `connection refused` |
| `blackhole` | cierra el listener y la UI/API muestran el comando de firewall a ejecutar | timeout de conexión (solo con el firewall) |
| `hang` | acepta, `SO_RCVBUF` mínimo, nunca lee ni responde | `write` bloqueado / timeout de escritura |
| `slow` | lee a `bytes_per_sec` con buffer de recepción pequeño | escritura lenta (backpressure) |
| `drop` | cierra con RST (`SetLinger(0)`) tras `after_bytes` | `connection reset` / `broken pipe` |
| `delay` | espera `ms` antes de empezar a leer el job | primera respuesta tardía |

`blackhole` no se puede hacer en user space: el kernel completa el handshake TCP antes que la app.
Comandos documentados:
- macOS: `echo "block drop in quick proto tcp from any to <ip> port <port>" | sudo pfctl -a printersim -f - && sudo pfctl -E`
  (el `pf.conf` por defecto ignora `lo0` con `set skip on lo0`; para probar desde la misma máquina
  sobre un alias de `lo0` hay que quitar esa línea).
- Linux: `sudo iptables -I INPUT -p tcp -d <ip> --dport <port> -j DROP`.
- Windows: `netsh advfirewall firewall add rule name=printersim dir=in action=block protocol=TCP localport=<port>`.

Por la misma razón, `delay` no puede retrasar el handshake, solo la lectura.

### 7.4 IP propia por impresora

Documentado en el README: macOS `sudo ifconfig lo0 alias 10.0.0.250`, Linux
`sudo ip addr add 10.0.0.250/32 dev lo`, y después `--printer name=kitchen,bind=10.0.0.250,port=9100`.

## 8. Jobs y almacenamiento (`internal/jobstore`)

Job: `id`, `printer`, `client` (IP:puerto), `started_at`, `ended_at`, `duration_ms`, `bytes`,
`status` (`receiving` | `held` | `printed` | `aborted`), `end_reason` (`eof` | `idle_timeout` | `reset` | `drop` | `too_large`),
`warnings`, `events` (cajón, beep, cortes).

- ID: `<printer>-<YYYYMMDDTHHMMSS.mmm>-<seq>`.
- Disco: `<jobs-dir>/<printer>/<YYYYMMDDTHHMMSS.mmm>-<seq>.bin` + `.json` con los metadatos.
- Al arrancar se lee el directorio para reconstruir el índice en memoria.
- Retención por impresora: `--retention-count` (defecto 500) y `--retention-age` (defecto 0 =
  desactivada). Se aplica al guardar cada job.
- Ops, texto y PNG se recalculan desde el `.bin` cuando se piden; no se guardan.
- `Wait(printer, count, timeout)`: bloquea hasta que la impresora tenga `count` jobs terminados.

## 9. Configuración

Flags (los de impresora también en YAML):

| Flag | Defecto | Descripción |
|---|---|---|
| `--config` | — | archivo YAML |
| `--printer` | `name=default,port=9100` | repetible; claves: `name`, `bind`, `port`, `width` (80\|58), `idle_timeout`, `busy_policy`, `model`, `firmware`, `maker`, `serial` |
| `--http` | `:8080` | dirección de la UI/API |
| `--jobs-dir` | `./jobs` | carpeta de jobs |
| `--retention-count` | `500` | jobs máximos por impresora (0 = sin límite) |
| `--retention-age` | `0` | edad máxima, p. ej. `72h` |
| `--console-render` | `false` | imprime el ticket en texto en la consola |
| `--log-level` | `info` | `debug`, `info`, `warn`, `error` |

YAML:

```yaml
http: ":8080"
jobs_dir: ./jobs
retention: { count: 500, age: 72h }
console_render: false
printers:
  - name: kitchen
    port: 9100
    width: 80
  - name: bar
    bind: 10.0.0.251
    port: 9100
    width: 58
    busy_policy: refuse
    idle_timeout: 5s
    identity: { model: TM-T20II, firmware: "1.00", maker: EPSON, serial: "SIM0001" }
```

La impresora `default` (puerto 9100) solo se crea si ni flags ni YAML definen impresoras.
Prioridad: flags > YAML > defectos. Un `--printer` con el mismo `name` que uno del YAML lo reemplaza.
Validación al arrancar: nombres únicos, sin dos impresoras en el mismo `bind:port`.

Consola, una línea por job:
`2026-10-06 14:03:11 kitchen 192.168.1.20:51544 3965B 120ms printed eof warnings=0 events=drawer`

## 10. API REST y eventos (`internal/web`)

| Método y ruta | Descripción |
|---|---|
| `GET /api/printers` | impresoras: config, estado, falla, tamaño de cola, dirección |
| `PATCH /api/printers/{name}` | cambia `state`, `failure`, `busy_policy`, `idle_timeout` |
| `GET /api/printers/{name}/jobs?limit=N` | metadatos, más reciente primero |
| `DELETE /api/printers/{name}/jobs` | borra los jobs (memoria y disco) |
| `GET /api/printers/{name}/jobs/wait?count=N&timeout=S` | bloquea hasta `N` jobs; `200` con jobs, `408` si vence |
| `GET /api/jobs/{id}` | metadatos + `raw_base64` + `ops` + `text` |
| `GET /api/jobs/{id}/raw` | descarga `.bin` |
| `GET /api/jobs/{id}/png` | descarga PNG |
| `GET /api/events` | SSE: `printer.updated`, `job.started`, `job.updated`, `job.finished`, `job.deleted` |

Ejemplo de `PATCH`:

```json
{ "state": { "paper_out": true }, "failure": { "mode": "slow", "bytes_per_sec": 200 } }
```

Errores: JSON `{"error": "..."}` con `400`, `404`, `408`.
Patrón de test recomendado: `DELETE` jobs → el cliente imprime → `wait?count=1` → afirmar sobre `text`.

## 11. UI web

Una página, sin build:
- Panel izquierdo: impresoras con dirección, interruptores de estado, selector de modo de falla con
  sus parámetros y, para `blackhole`, el comando de firewall con botón de copiar.
- Panel derecho: feed de jobs en vivo por SSE, filtrable por impresora. Cada tarjeta muestra:
  - el recibo (`<img>` del PNG a ancho real: 576 o 384 px CSS);
  - insignias de eventos (cajón, beep), estado (`held`, `printed`...) y número de warnings;
  - metadatos: hora, cliente, bytes, duración, motivo de fin;
  - pestañas "Commands" (lista de ops con su offset y hex, junto al hex crudo) y "Text";
  - descargas `.bin` y `.png`.
- Tema claro/oscuro según el sistema.

## 12. Tests

- `escpos`: tests de tabla por comando, incluyendo bytes partidos entre dos `Feed`. Fuzz test.
- Goldens:
  - `testdata/synthetic/`: generados una vez con `testdata/gen/` (Composer local con
    `mike42/escpos-php`; venv local con `python-escpos`) para QR, todos los barcodes, code pages,
    `ESC *`, `GS ( L`, beep, estilos y cortes.
  - Por fixture: `.ops.golden.json`, `.txt.golden` y `.png.golden`. Se regeneran con `go test ./... -update`.
- Corpus: `PRINTERSIM_CORPUS=/path/to/tickets go test ./internal/escpos -run Corpus`.
  Procesa todos los tickets y falla con cualquier panic. Muestra un resumen de warnings por comando.
  Se omite si la variable no existe.
- `printer`: integración con TCP real en `127.0.0.1:0`. Jobs secuenciales y concurrentes, idle
  timeout, `queue`/`refuse`, cada `DLE EOT`/`GS r`/`GS I`/ASB con cada estado, job `held`, y cada
  modo de falla con el error esperado en el cliente.
- `jobstore`: persistencia, recarga, retención, `Wait`.
- `web`: `httptest` para cada endpoint y para SSE.
- Ejemplos de cliente del README (PHP, Node, Python) ejecutados a mano en el slice 7.

## 13. Plan de construcción (slices verticales)

1. Captura TCP + consola + jobstore.
2. Parser + render de texto (+ goldens y corpus).
3. Render PNG + UI web.
4. Emulación de estado.
5. Modos de falla.
6. API de control (+ ejemplos PHPUnit, Jest, pytest).
7. Dockerfile + README.

Cada slice termina con sus tests en verde.

## 14. Docker

Multi-stage: `golang:1.27` compila con `CGO_ENABLED=0`; imagen final `gcr.io/distroless/static`.
`EXPOSE 9100 8080`, volumen `/jobs`. Para varias IPs: `--network host` (solo Linux) o mapear varios puertos.

## 15. Diferencias conocidas con hardware real

- `blackhole` y el retraso de handshake necesitan firewall del sistema.
- Un Epson real interpreta `DLE EOT` incluso dentro de datos de imagen; aquí el decoder respeta la
  longitud de la imagen.
- `DLE ENQ` no responde (como Epson), aunque el prompt lo pedía.
- Fuente Go Mono en lugar de la fuente interna de la impresora: mismas columnas, distinta forma.
- Sin page mode (`ESC L`), sin PDF417/MaxiCode/DataMatrix (se saltan con warning), sin NV graphics (`FS p`, `GS ( L` fn ≠ 50/112), sin USB/Bluetooth/serial.
- `ESC $` / `GS L` / `GS W` (posición y márgenes) se saltan con warning.
