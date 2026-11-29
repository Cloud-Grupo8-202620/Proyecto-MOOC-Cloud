# Entrega 5 — Checklist

| Rúbrica | Entregable | Estado |
|---|---|---|
| Análisis serverless | [analisis-serverless.md](analisis-serverless.md) | Hecho |
| Migración a la función | `backend/functions/scanfn`, `backend/scanner`, worker sin `media.scan`, pruebas Go | Hecho; verificado en GCP ([evidencia](evidencia/README.md)) |
| Terraform | `scripts/IaC/cloudrun/functions.tf` y archivos asociados; `terraform validate` y `terraform test` (18 pruebas) | Hecho; desplegado y actualizado con `apply` |
| Configuración y acceso | Variables `scan_fn_*`, cuentas dedicadas, secretos en Secret Manager, `.gitignore` de estado/tfvars/tfbackend | Hecho |
| Documentación | [despliegue.md](despliegue.md), [arquitectura.md](arquitectura.md), diagramas | Hecho |
| Evidencias y video | [evidencia/](evidencia/README.md), [video.md](video.md) | Hecho; [video](https://youtu.be/ENIiMTosaQY) |

El despliegue anterior (entrega 4, recursos `mooc4-*` en `proyecto-2-cloud-509714`) se eliminó el 2026-11-28, así que la entrega 5 se desplegó desde cero ese mismo día.
