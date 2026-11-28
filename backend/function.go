// Package scanentry es el punto de entrada que compila Cloud Build. El buildpack
// de Go importa el paquete que está en la raíz del código desplegado, así que
// aquí solo se registra la función; la lógica vive en functions/scanfn y la API
// en cmd/api.
package scanentry

import (
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/functions/scanfn"
	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
)

func init() {
	functions.CloudEvent(scanfn.EntryPoint, scanfn.ScanMedia)
}
