# Plataforma MOOC — Entrega 5, ISIS4426

API Go + procesamiento asíncrono, frontend React/Vite, PostgreSQL, Memorystore, ClamAV y almacenamiento de objetos: **tres servicios Cloud Run**, una **Cloud Run function** de segunda generación para el escaneo antimalware y **Pub/Sub** como mensajería, desplegados con Terraform.

**Estado:** entrega 5 desplegada con Terraform y verificada ([evidencias](docs/entrega5/evidencia/README.md), [video](https://youtu.be/ENIiMTosaQY), [cierre](docs/entrega5/cierre.md)). El despliegue de la entrega 4 se eliminó; para levantar la plataforma de nuevo, seguir la [guía de despliegue](docs/entrega5/despliegue.md).

## Documentación de entrega 5

- [Análisis serverless](docs/entrega5/analisis-serverless.md).
- [Arquitectura](docs/entrega5/arquitectura.md), con [diagramas](docs/entrega5/diagramas/).
- [Despliegue con Terraform](docs/entrega5/despliegue.md).
- [Evidencias](docs/entrega5/evidencia/README.md).
- [Video de sustentación](https://youtu.be/ENIiMTosaQY) ([guion](docs/entrega5/video.md)).

## Arquitectura

```
Navegador → Cloud Run frontend (0–3) → proxy /api → Cloud Run backend (0–3)
                                                      │ publish
                        ┌─────────────────────────────┴──────────────┐
                        ▼                                            ▼
              Pub/Sub media-scan                           Pub/Sub media-jobs
                        │ Eventarc                                   │ push OIDC
                        ▼                                            ▼
          Cloud Function scan-media (0–3) ──publish──>      Cloud Run worker (0–3)
Backend/función/worker → Cloud SQL · Cloud Storage   Backend → Memorystore Redis
Función → ClamAV (VM de soporte) · Backend → Mailpit (VM de soporte)
```

- Máximo configurado: **3 instancias** por servicio y por función.
- Worker y función privados: solo su cuenta disparadora tiene `run.invoker`.
- Secretos en Secret Manager; sin credenciales en el repositorio ni en las imágenes.
- Reentregas idempotentes; el transcode usa dead-letter a los 5 intentos y el escaneo una ventana máxima de reintentos.

## Documentación de entrega 4

- [Arquitectura y decisiones](docs/entrega4/arquitectura.md), con [diagramas](docs/entrega4/diagramas/).
- [Guía de despliegue](docs/entrega4/despliegue.md), [operación](docs/entrega4/operacion.md), [cierre](docs/entrega4/cierre.md) y [evidencias](docs/entrega4/evidencia/README.md).
- [Video de sustentación](https://youtu.be/vMCBK4uZPUE).

## Desarrollo local

Requiere Docker Compose reciente con soporte `!override`/`!reset`. Crear `.env` desde `.env.example`; las credenciales de ejemplo son solo locales.

```bash
# Desde la raíz; conserva los datos existentes.
docker compose -p mooc-local -f docker-compose.yml -f compose.dev.yml up -d --build
```

Compose levanta el emulador de Pub/Sub, crea los topics y suscripciones push al worker y a la función, además de PostgreSQL, Redis, MinIO/RustFS, ClamAV y Mailpit. Abrir <http://localhost:5180> o <http://mooc.localhost:5180>. El frontend conecta con la API por el proxy de Vite.

El registro público solo permite estudiantes. Para preparar un administrador local:

```bash
docker exec -i mooc-local-backend-1 ./main provision-admin <<'JSON'
{"username":"admin","email":"admin@test.invalid","password":"una-contraseña-de-12-a-72-bytes"}
JSON
```

La contraseña no debe quedar en argumentos, repositorio ni logs.

## Verificación

GitHub Actions ejecuta Go con race detector, integración PostgreSQL/Redis, build TypeScript/Vite, recorrido de navegador con Pub/Sub local, Terraform con mocks (IaaS y Cloud Run) y SonarQube efímero.

```bash
cd backend && go test ./...
cd ../frontend && pnpm run build
cd ../scripts/IaC/entrega3 && terraform init -backend=false && terraform validate && terraform test
cd cloudrun && terraform init -backend=false && terraform validate && terraform test
```

## Despliegue

Seguir [docs/entrega5/despliegue.md](docs/entrega5/despliegue.md). No aplicar planes viejos ni ejecutar `destroy` sin autorización.

Histórico: [entrega 3](docs/entrega3/arquitectura.md), [entrega 2](docs/entrega2/arquitectura.md).
