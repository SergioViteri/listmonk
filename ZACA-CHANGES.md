# ZACA-CHANGES

Cambios propios de Zacatrus sobre el fork de [`knadh/listmonk`](https://github.com/knadh/listmonk).
Objetivo: **fork mergeable**. Toda la lógica nueva vive en ficheros nuevos; donde
hay que tocar upstream, los hunks son mínimos, localizados y aditivos. **Sin
cambios de esquema ni migraciones de BD.**

- Rama `master` = espejo limpio del upstream (solo releases).
- Rama `zaca` = trabajo/deploy = upstream (arrancado desde el tag `v6.2.0`) + estos commits.
- Actualizar a una release oficial: `git fetch upstream --tags && git checkout zaca && git merge vX.Y.Z`.

---

## 1. Multiidioma (ES/FR) para piezas de cara al suscriptor

listmonk es mono-idioma por instancia: un único `*i18n.I18n` global (construido al
arranque con `app.lang`) sirve admin + páginas públicas + emails de sistema.
Aquí hacemos que **las piezas de cara al suscriptor** salgan en el idioma del
suscriptor. El **admin sigue mono-idioma** (idioma del equipo).

### Cómo se resuelve el idioma (cadena)

`attribs.lang` (override explícito, si está) → **tag `lang:xx` de la lista** del
contexto → `app.lang`.

- **Fuente principal: la lista.** Basta **etiquetar cada lista con `lang:es` /
  `lang:fr`** (panel → lista → Tags). El modelo de Zacatrus ya está segmentado
  ES/FR y todo lo de cara al suscriptor tiene contexto de lista, así que **no hace
  falta escribir nada por suscriptor**.
- **Override opcional:** si alguien (p.ej. el conector Odoo) setea
  `subscriber.attribs.lang` (campo JSON libre, sin migración), ese valor gana.

Por página: gestión/baja → tag de las listas del suscriptor; opt-in (página y
email) → tag de las listas del `?l=`/del alta; formulario → `app.lang` (sin
contexto de suscriptor). `normLang` normaliza (`es-ES`→`es`).

**Alcance:** página pública de gestión/baja (`subscription.html`), opt-in
(`optin.html`), formulario público (`subscription-form.html`) y el **email de
doble opt-in**. Fuera de alcance: archive/home (sin contexto de suscriptor →
siguen en `app.lang`).

### Fichero NUEVO
- **`cmd/i18n_zaca.go`** — Toda la lógica nueva:
  - `i18nStore`: caché lazy de `*i18n.I18n` por idioma (reutiliza el
    `getI18nLang` de upstream: base inglés + overlay del idioma) y de sets de
    plantillas de email por idioma. Idioma vacío/desconocido → default (`app.lang`).
  - Resolución de idioma: `subLang(sub)` lee el override `attribs.lang`;
    `listTagLang`/`listsLang`/`subsLang` derivan del tag `lang:xx` de la(s)
    lista(s); `subUUIDLang(subUUID)` aplica la cadena completa cargando
    suscriptor+listas; `normLang` normaliza (`es-ES`→`es`).
  - Constante `zacaI18nKey` (clave de `echo.Context`).

### Hunks mínimos en upstream
- **`cmd/main.go`** — (a) campo `zi *i18nStore` en el struct `App`; (b) construir
  `zi = newI18nStore(fs, urlCfg, i18n)` antes del hook de opt-in; (c) pasar `zi` a
  `makeOptinNotifyHook(...)`; (d) asignar `zi` en el `App{...}`.
- **`cmd/public.go`** — (a) `tplRenderer.Render`: si el handler dejó una instancia
  por-petición en `c.Get(zacaI18nKey)`, usarla para el campo `.L`; si no, el global
  (comportamiento original intacto). (b) En `SubscriptionPage` (resuelve con las
  suscripciones ya cargadas y localiza también el título/mensajes),
  `SubscriptionPrefs` (`a.subUUIDLang`) y `OptinPage` (`listsLang`): `c.Set(zacaI18nKey,
  a.zi.For(...))` tras resolver el idioma.
- **`cmd/subscribers.go`** — `makeOptinNotifyHook`: nuevo parámetro `zi *i18nStore`;
  resuelve el idioma del suscriptor y renderiza asunto + plantilla del email en ese
  idioma vía `notifs.NotifyWithTpls`.
- **`internal/notifs/notifs.go`** — `NotifyWithTpls(tpls, ...)` (aditivo): permite
  renderizar con un set de plantillas por idioma. `Notify(...)` ahora delega en él
  con el set global (sin cambio de comportamiento).

**Mensajes de las páginas de confirmación/error (`message.html`).** Esas páginas
(`makeMsgTpl`) reciben los textos **ya traducidos** desde el handler con `a.i18n`
(global), así que no los cubría el cambio de `.L` en plantillas. Helper
`a.langOf(c)` (en `cmd/i18n_zaca.go`) devuelve la instancia por-petición del
contexto (o `app.lang`); los handlers de suscriptor la usan para construir los
mensajes: opt-in confirmado (`confirmOptinSubscription`), baja/gestión
(`SubscriptionPrefs`), opt-in (`OptinPage` título), export/wipe. `Render` también
pasa a usar `langOf`.

### Plantillas públicas (edición mecánica)
Las plantillas de suscriptor traducían con el funcmap **global** `{{ L.T }}` (ligado
en parse-time → no varía por petición). Se cambian a `{{ $.L.T }}` (campo `.L` del
`tplData`, resuelto por petición). Se usa `$.L` (raíz) y no `.L` para que funcione
también dentro de bloques `{{ range }}` (donde el punto se rebindea).
- `static/public/templates/subscription.html` (17), `optin.html` (4),
  `subscription-form.html` (8).
- `static/public/templates/index.html` — header/footer compartidos: 2 strings
  (`archiveTitle` del RSS y `poweredBy` del pie) a `$.L.T`, para que el pie de la
  página del suscriptor quede en su idioma. archive/home no setean idioma → `app.lang`.

**Overrides de textos (estilo Zacatrus, tuteo — nunca "usted"/"vous").** Los JSON de
upstream (`i18n/es.json`, `i18n/fr.json`) usan trato formal. En vez de editarlos
(conflictos en merges), se aplica un **overlay parcial** propio por idioma:
`cmd/i18n-zaca/es.json` y `cmd/i18n-zaca/fr.json` (solo las claves a corregir),
embebidos con `go:embed` y cargados con `i18n.Load` sobre la instancia de cada
idioma en `i18nStore.For(lang)`. ES en tuteo; FR en tutoiement (decidido con Sergio).
Para añadir/ajustar un texto: editar esos JSON (upstream intacto).

Las plantillas de email (`static/email-templates/*.html`) **no se tocan**: el set se
parsea por idioma con el funcmap `L` ya ligado al idioma correcto, así que `{{ L.Ts }}`
resuelve solo (header/footer del email incluidos).

---

## 2. Build / deploy: imagen propia

### Fichero NUEVO
- **`Dockerfile.zaca`** — Imagen multi-stage que **compila desde fuente** (el
  `Dockerfile` oficial solo copia un binario ya empaquetado). Stage build: `node:20`
  + Go 1.26.10 → `make dist`. Stage run: idéntico al oficial (alpine + entrypoint)
  más `apk upgrade` previo (ver «Dependencias» más abajo).
  La versión se pasa por `--build-arg LISTMONK_VERSION` (el `.git` está excluido por
  `.dockerignore`).
- **`Dockerfile.zaca.dockerignore`** — ignore de contexto específico (BuildKit lo
  prioriza sobre `.dockerignore`). Igual que el de upstream pero **manteniendo
  `**/.gitignore`** en el contexto: el `prebuild` del frontend hace
  `eslint --ignore-path .gitignore src`, que aborta con ENOENT si `frontend/.gitignore`
  se excluye. No se toca el `.dockerignore` de upstream (mergeable).

Flujo de deploy (sin registry ni CI):
```bash
docker build --pull -f Dockerfile.zaca --build-arg LISTMONK_VERSION=v6.2.0-zaca \
  -t listmonk-zaca:v6.2.0-zaca .
docker save listmonk-zaca:v6.2.0-zaca | ssh ubuntu@news 'docker load'
# en news: /opt/listmonk/docker-compose.yml -> image: listmonk-zaca:v6.2.0-zaca
ssh ubuntu@news 'cd /opt/listmonk && docker compose up -d'
```
Rollback = apuntar `image:` al tag anterior. Se reutiliza el stack existente
(Postgres oficial + `.env`); sin migraciones propias.

### Dependencias (parche de seguridad, escaneo mensual Amazon DPP)
Upstream no ha publicado ninguna release estable posterior a `v6.2.0` (solo
`v7.0.0-beta.1`), así que **no se rebasa**: se suben a mano, sin tocar código Go.
- **`go.mod` / `go.sum`** — `echo/v4` 4.13.4 → 4.16.3 (CRITICAL), `go-jose/v4`
  4.1.4 → 4.1.8, `x/crypto` 0.45.0 → 0.58.0, `x/net` 0.47.0 → 0.62.0, `x/image`
  0.38.0 → 0.47.0, `x/mod` 0.33.0 → 0.42.0, `x/text` 0.35.0 → 0.43.0 (más lo que
  arrastran: `gommon`, `go-colorable`, `go-isatty`, `x/sys`, `x/time`). La directiva
  `go` no cambia. Al rebasar sobre una release nueva de upstream, si trae estas
  versiones o superiores, este bloque desaparece solo; si no, volver a subirlas.
- **`Dockerfile.zaca`** — stdlib de Go: la imagen del toolchain pasa de
  `golang:1.26.1` a `golang:1.26.10` (stdlib corregida), y la etapa final hace
  `apk upgrade` antes de instalar paquetes (libssl3/libcrypto3 y demás). Construir
  siempre con `docker build --pull`: `alpine:latest` y `node:20-bookworm` se
  cachean en el host y sin `--pull` se reutiliza una base vieja con sus CVE.
- Verificado (04-nov-2026): `trivy fs go.mod` → 0 CRITICAL/HIGH (antes: 1 CRITICAL +
  27 HIGH solo en módulos Go); binario compilado con Go 1.26.10 → `trivy rootfs`
  0 vulnerabilidades (con Go 1.26.8 aún salían 4 HIGH de stdlib, de ahí 1.26.10).

---

## 3. Preheader (preview text) por campaña

El preheader es el fragmento que los clientes de correo muestran junto al asunto
en la bandeja de entrada. Sin él, el cliente coge lo primero que encuentra en el
`<body>`, que en las plantillas de listmonk suele ser el enlace de "ver en el
navegador" (`static/email-templates/default.tpl`). Upstream lo rechazó
(knadh/listmonk#1240, apoyada en #924), así que vive en el fork. Hasta ahora se
resolvía a mano metiendo un `div` oculto al principio del cuerpo en cada campaña
(caso real: campaña 7, Tsukimi FR, importada de Brevo).

**Sin migración:** se guarda bajo la clave `preheader` de la columna `attribs`
(JSONB) de `campaigns`, que ya existía sin usar. El API de creación/actualización
de campañas ya lee y escribe `attribs` tal cual (`queries/campaigns.sql`,
`internal/core/campaigns.go`), así que el modelo y el API no necesitaron ningún
cambio: guardar y leer el preheader por API ya funcionaba antes de este commit,
sin más que mandar `{"attribs": {"preheader": "..."}}`.

### Fichero NUEVO
- **`internal/manager/preheader_zaca.go`** — Toda la lógica de inyección:
  - `zacaCampaignPreheader(c)` lee y recorta `attribs.preheader`.
  - `zacaInjectPreheader(body, c)` inserta un elemento oculto justo después de
    `<body ...>` con el texto (escapado con `html.EscapeString`, así que una
    comilla o un `<` no pueden romper el HTML ni inyectar nada) y un relleno de
    caracteres invisibles (`&zwnj;&nbsp;` repetido) para que el cliente de correo
    no arrastre el resto del cuerpo al hueco que deja un preheader corto.
  - Es no-op si el content type es `plain` (no hay `<body>` que inyectar), si no
    hay preheader configurado (**campaña sin preheader = comportamiento idéntico
    al de hoy, nada de divs vacíos**) o si no se encuentra un tag `<body>` en el
    HTML renderizado.
- **`internal/manager/preheader_zaca_test.go`** — Cobertura de los casos de
  arriba más el escapado (`<script>`, comillas simples/dobles, `&`).

### Hunk mínimo en upstream
- **`internal/manager/message.go`** — En `CampaignMessage.render()`, tras
  ejecutar la plantilla compilada de la campaña, `m.body` pasa por
  `zacaInjectPreheader(...)` antes de usarse. Es el único punto de la base de
  código por el que pasa **todo** render de campaña (envío real vía
  `manager/pipe.go`, envío de prueba, ambos previews del navegador y el archivo
  público — todos llaman a `Manager.NewCampaignMessage`), así que un solo hook
  cubre todos los caminos sin tocar cada handler.

### Decisiones (documentadas, no automáticas)
- **Campaña que ya trae un preheader a mano en el HTML** (el caso de la 7): el
  sistema **no intenta detectarlo**. Sniffear HTML arbitrario para adivinar "esto
  es un preheader manual" es frágil (falsos positivos con cualquier otro bloque
  oculto al principio del body, falsos negativos si no usa `display:none` inline)
  y este fork no tiene infraestructura para validarlo contra casos reales. La
  regla es simple y predecible: si `attribs.preheader` está vacío, no se toca
  nada (igual que hoy); si se rellena, se inyecta siempre. Al adoptar el campo en
  una campaña que ya tenía el div manual, hay que quitar el div a mano — si no,
  quedan los dos.
- **Tipos de contenido:** aplica a `html`, `richtext`, `markdown` y `visual`
  (todas acaban siendo un documento HTML con `<body>`). No aplica a `plain`: no
  hay preheader en texto plano.
- **Preview y envío de prueba usan el `attribs` ya guardado en BD**, igual que el
  resto de `attribs` hoy — no hay ningún camino en el código que sobrescriba
  `attribs` con lo que llega en la petición de preview/test (solo lo hacen
  `subject`, `body`, `content_type`, etc.). Para ver el preheader en un preview o
  un envío de prueba hace falta guardar la campaña primero.
- El texto del preheader **no es una plantilla**: se trata como texto literal
  (solo escapado, sin expresiones `{{ }}`), a diferencia del asunto o el cuerpo.

### Panel
- **`frontend/src/views/Campaign.vue`** — Campo de texto "Preheader" junto al
  asunto, deshabilitado para campañas en texto plano. En `onSubmit`, el valor se
  pliega dentro de `form.attribs.preheader` (o se borra la clave si se deja
  vacío), preservando cualquier otra clave que ya hubiera en el `attribs` JSON en
  bruto (pestaña "Attribs" existente). Ya no hace falta tocar esa pestaña para
  fijar el preheader, pero sigue funcionando para quien prefiera editar el JSON
  directamente.
- **`i18n/en.json`, `i18n/es.json`, `i18n/fr.json`** — Claves nuevas
  `campaigns.preheader`, `campaigns.preheaderHelp` y
  `campaigns.preheaderPlainDisabled` (etiqueta y ayuda del campo). Estas son
  claves *nuevas*, no overrides de las que ya usa upstream, así que se añaden
  directamente a los JSON de upstream sin pasar por el mecanismo de overlay de la
  sección 1 (ese mecanismo existe para evitar conflictos al pisar valores que
  upstream también toca; una clave nueva no tiene ese riesgo).

---

## 4. Ocultar envíos automáticos en la lista de campañas

La bienvenida automática de la Newsletter ES (desde el 11-nov-2026) crea **una
campaña nueva por cada grupo de altas** (listmonk no reenvía una campaña ni tiene
envíos automáticos): unas 4 al día, hasta 16 con las bienvenidas 2/4 a 4/4. Esas
campañas llevan la etiqueta `bienvenida-auto` y saturan la pantalla de campañas.
La serie francesa hace lo mismo con la etiqueta `bienvenue-auto`. Son dos
etiquetas a propósito: el reloj `bienvenida-envio` separa las series por ellas.
Borrarlas rompería el enlace de baja de los correos ya enviados y sus
estadísticas, así que se **ocultan, no se tocan**.

**Sin migración:** solo lee la columna `tags` de `campaigns`, que ya existe.

- **Panel:** casilla «Ocultar envíos automáticos» junto al buscador de
  `Campaigns.vue`, **marcada por defecto**. Desmarcada se ve todo, como en upstream.
  El estado se recuerda en el navegador (`localStorage`, clave
  `zaca.campaigns.hideAuto`; si no hay `localStorage`, vale el por defecto).
  Al cambiarla vuelve a la página 1 y se limpia la selección.
- **API:** parámetro nuevo `exclude_tag` (repetible, como `tag`) en
  `GET /api/campaigns` y en `DELETE /api/campaigns` (borrado por consulta). **Sin el
  parámetro el API es idéntico al de upstream.** El filtro va en la consulta SQL y
  no en la vista, así que `total` y la paginación cuadran, y la búsqueda por nombre
  sigue funcionando (se combina con `query`, `status` y `tag`).
- **Borrado masivo:** «seleccionar las N campañas» borra *por consulta*, no por
  ids; sin cubrirlo, con la casilla marcada se llevaría por delante también las
  ocultas. Por eso el `DELETE` por consulta respeta el mismo `exclude_tag` (el
  panel lo manda). El borrado por ids no lo mira: lo que se marca a mano se borra.
- Las etiquetas ocultas están fijas en `frontend/src/zaca/hideAutoCampaigns.js`
  (`AUTO_TAGS`: `bienvenida-auto` y `bienvenue-auto`). Para ocultar otra, se añade ahí.
- Ojo con `tags` NULL: hay campañas sin etiquetas (en la copia de prod, 16 de 91).
  La condición SQL usa `COALESCE(tags, '{}')`; sin él, `NOT (x && NULL)` es NULL y
  esas campañas desaparecerían del listado.

### Ficheros NUEVOS
- **`cmd/campaigns_zaca.go`** — `zacaExcludeTagsParam(c)`: lee `?exclude_tag=`.
- **`internal/core/campaigns_zaca.go`** — `zacaExcludeTags(tags)`: normaliza la
  lista (sin vacías ni repetidas, nunca nil).
- **`frontend/src/zaca/hideAutoCampaigns.js`** — mixin de Vue con el estado de la
  casilla, la persistencia y los parámetros extra de la API.

### Hunks mínimos en upstream
- **`queries/campaigns.sql`** — `query-campaigns`: una línea más en el `WHERE`
  (`$9`, al final para no renumerar). `delete-campaigns`: un `AND` más (`$5`).
- **`internal/core/campaigns.go`** — `QueryCampaigns` y `DeleteCampaigns` reciben
  `excludeTags` y lo pasan a la consulta (2 firmas + 2 llamadas).
- **`cmd/campaigns.go`** — `GetCampaigns` y `DeleteCampaigns` pasan
  `zacaExcludeTagsParam(c)` (2 llamadas, sin variables nuevas).
- **`frontend/src/views/Campaigns.vue`** — `mixins`, la casilla (`b-checkbox`),
  `...this.zacaExcludeParams()` en `getCampaigns` y en el borrado por consulta.
- **`i18n/{en,es,fr}.json`** — clave nueva `campaigns.hideAuto`.

---

## 5. «[TEST]» en el asunto de los envíos de prueba

Pedido por Marketing (26-nov-2026): una prueba mandada desde el panel («Enviar
prueba») llegaba con el mismo asunto que la campaña real, y quien la recibía podía
creer que era el envío de verdad. Ahora el asunto de la prueba lleva `[TEST] `
delante. Si el asunto ya empieza por `[TEST]`, no se repite.

- Solo afecta a `POST /api/campaigns/:id/test`. El envío real de la campaña no pasa
  por ese handler, y las vistas previas tampoco. No se guarda nada: el asunto de la
  campaña en la base no cambia.
- El asunto se compila después como plantilla, así que un `{{ ... }}` sigue
  funcionando.

### Hunk mínimo en upstream
- **`cmd/campaigns.go`** — `TestCampaign`: `camp.Subject = zacaTestSubject(req.Subject)`
  (una línea).

### En fichero propio
- **`cmd/campaigns_zaca.go`** — `zacaTestSubject(subject)` y la constante
  `zacaTestPrefix`.

---

## 6. Entrar con Authentik (OIDC) desde un host distinto de `app.root_url`

Pedido por Sergio (11-dic-2026): el admin se entra con Authentik
(`https://auth.zacatrus.com`) desde `https://listmonk.zacatrus.com`, solo por la VPN.
Upstream arma la dirección de vuelta del OIDC con `app.root_url`
(`{root_url}/auth/oidc`), pero nuestro `root_url` es `https://news.zacatrus.com`: es
el que sale en los enlaces de los correos (baja, ver en el navegador), no se puede
cambiar, y Caddy no sirve ahí ni `/auth/oidc` ni el admin.

- Clave nueva **`security.oidc.redirect_url`**, que se lee del `config.toml` o de la
  variable **`LISTMONK_security__oidc__redirect_url`**. Es la URL de vuelta completa,
  tal cual está registrada en Authentik (modo estricto):
  `https://listmonk.zacatrus.com/auth/oidc`. Si está vacía, lo de upstream
  (`{root_url}/auth/oidc`): **sin ponerla no cambia nada**.
- No vive en los ajustes de la BD (el `security.oidc` de `models.Settings` no la
  tiene), así que guardar los ajustes desde el panel no la pisa: los ajustes de la BD
  se cargan después del entorno, pero se fusionan clave a clave (test
  `TestZacaOIDCRedirectURLFromEnvSurvivesDBSettings`).
- **Cookie de sesión y salto final a `/admin`: no hace falta tocar nada.** Las dos
  cookies del flujo (`nonce`, que pone la página de login, y la de sesión) se ponen
  sin `Domain`, o sea para el host en el que está el navegador; y el salto final es
  relativo (`utils.SanitizeURI(state.Next)` se queda solo con la ruta). Con la vuelta
  en `listmonk.zacatrus.com`, la sesión queda en `listmonk.zacatrus.com` y el salto va
  a su `/admin`, sea cual sea `root_url`.
- **Condición:** el login con Authentik tiene que empezar en el mismo host que
  `redirect_url`, porque la cookie `nonce` se pone en el host de la página de login.
  Desde la dirección vieja (`fleet.tail5944c.ts.net`) el botón de Authentik vuelve a
  `listmonk.zacatrus.com` sin esa cookie y da «petición no válida» (reintentar desde
  ahí ya funciona). La contraseña sigue valiendo en las dos direcciones, y los
  usuarios API no cambian.
- Detalle conocido: la pantalla Ajustes → Seguridad sigue enseñando como «URL de
  redirección» `{root_url}/auth/oidc` (lo calcula el frontend de upstream). La que
  vale es `redirect_url`.

### Fichero NUEVO
- **`internal/auth/oidc_zaca.go`** — `ZacaOIDCRedirectURL(rootURL, redirectURL)`.
  Va en `internal/auth` y no en `cmd/` para poder probarla (el paquete `main` lee la
  config en `init()` y no admite tests).
- **`internal/auth/oidc_zaca_test.go`** — con y sin `redirect_url`; que la variable
  de entorno sobrevive a los ajustes de la BD; y una vuelta OIDC completa contra un
  proveedor falso (`httptest`): el `redirect_uri` que recibe el proveedor es
  `redirect_url` tanto al pedir el login como al canjear el código (Authentik lo
  comprueba en los dos).

### Hunk mínimo en upstream
- **`cmd/init.go`** — `initAuth`: `RedirectURL: auth.ZacaOIDCRedirectURL(...)` en vez
  del `fmt.Sprintf` con `app.root_url` (una línea).

---

## Verificación

1. Local (`make run`): suscriptores con `attribs {"lang":"fr"}` / `{"lang":"es"}` →
   la página pública de gestión/baja sale en FR / ES; sin `lang` → `app.lang`. Admin
   sin cambios.
2. Email de doble opt-in en el idioma del suscriptor.
3. Mergeabilidad: `git merge upstream/nightly` (o el siguiente tag) sin conflictos
   relevantes; `git diff v6.2.0..zaca --stat` pequeño y acorde a este documento.
4. `docker build -f Dockerfile.zaca ...` construye sin error.
5. Preheader: `go test ./internal/manager/...` cubre la inyección/escapado; sin
   entorno de staging, no se ha podido verificar en un cliente de correo real cómo
   se ve el snippet de la bandeja de entrada (Gmail/Outlook/Apple Mail truncan y
   rellenan de forma distinta) — pendiente de confirmar visualmente tras el
   despliegue.
6. Ocultar envíos automáticos: copia local del volcado de prod (Postgres 17) con 30
   campañas `bienvenida-auto` de prueba añadidas. Con la casilla marcada: 92 de 122
   (las 16 con `tags` NULL siguen), ninguna `bienvenida-auto`, páginas y total
   cuadran, la búsqueda por nombre funciona; desmarcada: 122. «Seleccionar todas» +
   borrar con la casilla marcada deja intactas las 30 ocultas. Preheader y páginas
   públicas ES/FR sin cambios.
   Con la serie FR (`bienvenue-auto`), base temporal con 25 ES + 25 FR automáticas y
   17 más: marcada, 17 (antes 42); desmarcada, todas; «seleccionar todas» + borrar
   deja intactas las 50 automáticas (antes se llevaba las 25 FR).
7. «[TEST]» en las pruebas: la función se prueba aparte (el paquete `main` lee la
   config en `init()` y no admite tests); tras desplegar, una prueba desde el panel
   llega con `[TEST] ` delante y la campaña real sale con su asunto.
8. Authentik desde otro host: `go test ./internal/auth/` (con y sin `redirect_url`,
   entorno + ajustes de la BD, y vuelta OIDC completa contra un proveedor falso). Con
   la función devolviendo lo de upstream, los tres tests fallan. Además, el binario
   completo contra un Postgres temporal y un proveedor OIDC falso con vuelta estricta,
   `root_url=https://news.zacatrus.com` y la variable apuntando a
   `listmonk.zacatrus.com`: login → proveedor → `/auth/oidc` → `302 /admin` → `200`, la
   cookie `session` queda en `listmonk.zacatrus.com` y `/api/profile` devuelve el
   usuario. Empezando desde la dirección vieja: «Invalid auth request» (la condición de
   arriba). Contraseña: entra en las dos direcciones. Sin la variable: la vuelta es
   `https://news.zacatrus.com/auth/oidc`, como en upstream. No probado aquí: la imagen
   con `Dockerfile.zaca` (sin acceso a Docker) ni el login contra el Authentik real.
