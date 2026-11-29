# Video de sustentación — Entrega 5

Enlace (acceso para el evaluador): **PENDIENTE — pegar aquí el enlace tras grabarlo** (máximo 20 minutos).

## Antes de grabar

1. Desplegar siguiendo [despliegue.md](despliegue.md) (≈ 20 min) y crear el administrador. **Grabar el `plan` y el `apply` de este despliegue** y acelerar o cortar la espera en la edición.
2. Esperar ~3 min a que ClamAV cargue las firmas.
3. Tener un usuario profesor, un video pequeño ya subido y procesado (anotar su `RESOURCE_ID` y su clave en el bucket `originals`) y otro listo para subir.
4. Generar el grafo (ver [Herramientas](#herramientas)).
5. Abrir las pestañas: VS Code, consola de GCP (Cloud Run, Pub/Sub, Logs) y la aplicación.
6. No mostrar `terraform.tfvars`, `*.tfstate` ni valores de secretos. No usar la ruta TUS (responde 500).

## Guion (≈ 5 min)

### 1. Qué cambió (0:00–0:50)

**Mostrar:** tabla de [analisis-serverless.md](analisis-serverless.md) y el diagrama de [arquitectura.md](arquitectura.md).

> "En la entrega 4 el worker de Cloud Run escaneaba y transcodificaba. Ahora el escaneo antimalware corre en una Cloud Function de segunda generación activada por Pub/Sub. La elegimos porque es corta, orientada a eventos, ya era idempotente y usa Cloud SQL y Cloud Storage. El transcode se queda en Cloud Run porque ffmpeg necesita CPU sostenida. Las demás oportunidades quedaron documentadas."

### 2. Código (0:50–1:50)

**Mostrar en VS Code:** `backend/functions/scanfn/function.go` (`ScanMedia`), `backend/scanner/service.go` (`Handle`) y `backend/worker/` (ya no hay escaneo).

> "El backend publica `media.scan` en un topic nuevo. La función lee el recurso, pasa el archivo de Storage a ClamAV y guarda el resultado. Si está limpio, publica el transcode; si está infectado, borra el original. Un error transitorio se reintenta. Si el mensaje llega repetido, el estado en la base evita escanear otra vez. Tras una hora de reintentos, el recurso queda como fallido."

### 3. Terraform (1:50–3:00)

**Mostrar:** `functions.tf` (`build_config`, `service_config`, `event_trigger`), `pubsub.tf` (topic `scan`), el grafo y la grabación del `plan` y `apply`. Cerrar con un `terraform plan` sin cambios.

> "Terraform gestiona Cloud Run, Pub/Sub, la función y sus dependencias. Empaqueta el código y, si cambia, el hash redespliega la función. El disparador usa Eventarc con reintentos. Cada identidad tiene su cuenta de servicio, y los secretos están en Secret Manager. El estado y las variables no se versionan. Se despliega con `init`, `plan` y `apply`."

### 4. Configuración en GCP (3:00–3:40)

**Mostrar en la consola:**
- Cloud Run → `mooc4-scan-media`: activador, reintentos, escalamiento, cuenta de servicio, red y variables/secretos (solo nombres).
- Pub/Sub → topic `mooc4-media-scan` y la suscripción `eventarc-...`.

> "La función solo acepta tráfico interno y solo la cuenta del disparador puede invocarla. Llega a Cloud SQL y ClamAV por la VPC."

### 5. Tarea real (3:40–5:00)

**Mostrar:** subir el video en la aplicación y luego los logs de `mooc4-scan-media` (`recurso N limpio`), los del worker y el video reproduciéndose. Si el transcode tarda, cortar la espera.

Después, republicar el mensaje del video ya procesado:

```bash
RESOURCE_ID=<id> OBJECT_KEY=<clave> REPUBLISH=1 scripts/entrega5/probar_scan.sh /tmp/demo-scan
```

**Mostrar:** logs del worker con `ya procesado (idempotente), skip`.

> "Subimos un video: el mensaje pasa por Pub/Sub, la función lo marca limpio y el worker lo transcodifica. Al repetir el mensaje no se vuelve a escanear ni a transcodificar."

Opcional, si sobra tiempo: subir el archivo de prueba EICAR y mostrar que queda `infected`.

## Herramientas

- **`terraform graph` + Graphviz** (dependencias reales del código). Abrir el SVG en el navegador y usar zoom:

  ```bash
  cd scripts/IaC/cloudrun && terraform graph | dot -Tsvg > /tmp/terraform-graph.svg && open /tmp/terraform-graph.svg
  ```

- **Extensión HashiCorp Terraform para VS Code:** resaltado, esquema del archivo y salto entre referencias.
- **Diagramas Mermaid** de [diagramas/](diagramas/): más legibles que el grafo para explicar la arquitectura.
