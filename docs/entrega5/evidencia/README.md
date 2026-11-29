# Evidencias — Entrega 5

Capturas tomadas el 28 de noviembre de 2026 (los logs salen en hora UTC, por eso aparece el 29), después de desplegar todo desde cero con Terraform siguiendo [despliegue.md](../despliegue.md).

## 1. Despliegue con Terraform

El plan inicial era crear 123 recursos (aparte del registro de imágenes, que se crea antes). En el primer `apply` falló la función por un permiso que todavía no se había propagado (era la primera vez que se activaba Eventarc). Volvimos a ejecutar `plan` y `apply` y se crearon los 2 recursos que faltaban. La última parte de la captura es una actualización: cambiamos el script de arranque de la VM y Terraform modificó solo ese recurso.

![Resumen de los apply](capturas/00-apply.png)

Después de todo, `terraform plan` ya no muestra cambios:

![Plan sin cambios](capturas/01-terraform-plan.png)

La función, los topics y los servicios quedaron activos:

![Recursos en GCP](capturas/02-recursos-gcloud.png)

## 2. Tarea real: Pub/Sub → función → resultado

Subimos archivos por la API con URL firmada, que es el mismo camino que usa la interfaz.

El recurso 3 (un video) salió limpio. El recurso 4 era el archivo de prueba EICAR (no es un virus real, sirve para probar antivirus) y la función lo marcó como infectado y borró el archivo:

![Logs limpio e infectado](capturas/03-logs-limpio-infectado.png)

En la misma captura, el primer intento del recurso 3 falla porque la API publica el mensaje antes de que el archivo termine de subir. Pub/Sub lo reenvía unos segundos después y ahí sí pasa.

## 3. Reintentos

El recurso 2 se subió cuando ClamAV todavía no estaba disponible. La función devolvió error, el mensaje se siguió reintentando y cuando ClamAV arrancó se procesó solo, sin tocar nada del recurso:

![Reintentos](capturas/04-logs-reintentos.png)

## 4. Mensaje repetido sin efectos duplicados

Publicamos dos veces más el mensaje del recurso 3 con `scripts/entrega5/probar_scan.sh`. La función no volvió a escanear y el worker respondió `ya procesado (idempotente), skip`. El estado del recurso (incluida su fecha de actualización) quedó igual.

![Logs del worker](capturas/05-logs-worker.png)

## 5. Secretos y estado fuera del repositorio

En git solo están los `.example`; el estado y el `tfvars` están ignorados y las contraseñas viven en Secret Manager.

![Secretos y estado](capturas/06-secretos-y-estado.png)

## 6. Consola de Google Cloud

Los mismos recursos vistos en la consola (en los registros, la columna de hora está en hora de Colombia).

Los cuatro servicios activos. La función solo acepta tráfico interno y pide autenticación:

![Servicios de Cloud Run](capturas/consola/01-servicios-cloud-run.jpg)

El activador de la función escucha el topic `mooc4-media-scan`, tiene su propia cuenta de servicio y los reintentos habilitados. En la gráfica se ven los errores del principio y después las respuestas correctas:

![Activador de la función](capturas/consola/02-activador-funcion.jpg)

Topics y suscripciones. La suscripción `eventarc-...` la crea Eventarc para la función:

![Temas de Pub/Sub](capturas/consola/03-temas-pubsub.jpg)

![Suscripciones de Pub/Sub](capturas/consola/04-suscripciones-pubsub.jpg)

Registros de la función durante los reintentos y la recuperación:

![Registros de la función](capturas/consola/05-registros-funcion.jpg)

El archivo EICAR detectado como infectado:

![Archivo infectado](capturas/consola/06-archivo-infectado.jpg)

El worker generando el HLS y saltándose el mensaje repetido:

![Worker idempotente](capturas/consola/07-worker-idempotente.jpg)

Cuentas de servicio separadas por rol, sin claves descargadas:

![Cuentas de servicio](capturas/consola/08-cuentas-de-servicio.jpg)

Los secretos (solo nombres), creados por Terraform:

![Secretos](capturas/consola/09-secretos.jpg)

Buckets, base de datos y la VM de soporte, que no tiene IP externa:

![Buckets](capturas/consola/10-buckets.jpg)

![Cloud SQL](capturas/consola/11-cloud-sql.jpg)

![VM de soporte](capturas/consola/12-vm-soporte.jpg)

## Cosas que encontramos al desplegar

- **ClamAV no arrancó la primera vez:** la VM intentó descargar la imagen antes de que Cloud NAT diera salida a internet. Agregamos reintentos en `support_startup.sh`. Después de aplicarlo reiniciamos la VM.
- **ClamAV tarda unos 3 minutos** en cargar las firmas al encender la VM. Mientras tanto los mensajes se reintentan.
- **La ruta TUS (`/api/v1/uploads`) responde error 500** contra Cloud Storage (`SignatureDoesNotMatch`). La interfaz no la usa y esta entrega no la modificó; queda pendiente.
