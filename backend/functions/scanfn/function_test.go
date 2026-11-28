package scanfn

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/queue"
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/scanner"
	"github.com/cloudevents/sdk-go/v2/event"
)

func evento(t *testing.T, data messagePublishedData) event.Event {
	t.Helper()
	e := event.New()
	e.SetID("e1")
	e.SetType("google.cloud.pubsub.topic.v1.messagePublished")
	e.SetSource("//pubsub.googleapis.com/projects/p/topics/t")
	if err := e.SetData(event.ApplicationJSON, data); err != nil {
		t.Fatal(err)
	}
	return e
}

// Los mensajes que nunca podrán procesarse se confirman (nil) sin tocar la base
// de datos: devolver error provocaría reintentos inútiles hasta agotar la
// retención del topic.
func TestMensajesInvalidosSeConfirman(t *testing.T) {
	var ajeno, sinPayload messagePublishedData
	ajeno.Message.Attributes = map[string]string{"type": "media.transcode"}
	sinPayload.Message.Attributes = map[string]string{"type": "media.scan"}
	sinPayload.Message.Data = []byte("no es json")

	for name, d := range map[string]messagePublishedData{"tipo ajeno": ajeno, "payload inválido": sinPayload} {
		if err := ScanMedia(context.Background(), evento(t, d)); err != nil {
			t.Errorf("%s: se esperaba nil, llegó %v", name, err)
		}
	}
}

func TestEventoSinCuerpoSeConfirma(t *testing.T) {
	e := event.New()
	e.SetID("e2")
	e.SetType("x")
	e.SetSource("s")
	_ = e.SetData(event.ApplicationJSON, json.RawMessage(`"texto"`))
	if err := ScanMedia(context.Background(), e); err != nil {
		t.Fatalf("se esperaba nil, llegó %v", err)
	}
}

// Un arranque fallido no puede dejar la instancia inservible: cada entrega
// vuelve a intentarlo y, mientras dure la ventana, se devuelve error.
func TestArranqueFallidoSeReintenta(t *testing.T) {
	llamadas := 0
	original := build
	t.Cleanup(func() { build, svc = original, nil })
	svc = nil
	build = func(context.Context) (*scanner.Service, error) {
		llamadas++
		if llamadas == 1 {
			return nil, errors.New("cloud sql no disponible")
		}
		return &scanner.Service{}, nil
	}

	var d messagePublishedData
	d.Message.Attributes = map[string]string{"type": "media.scan"}
	d.Message.Data = []byte(`{}`) // incompleto: con servicio listo se confirma
	d.Message.PublishTime = time.Now()

	if err := ScanMedia(context.Background(), evento(t, d)); err == nil {
		t.Fatal("primera entrega: se esperaba error para reintentar")
	}
	for i := 0; i < 2; i++ {
		if err := ScanMedia(context.Background(), evento(t, d)); err != nil {
			t.Fatalf("entrega posterior: %v", err)
		}
	}
	if llamadas != 2 {
		t.Fatalf("arranques = %d, se esperaban 2 (uno fallido y uno reutilizado)", llamadas)
	}
}

// Sin base de datos no se puede persistir el fallo, así que no se confirma ni
// siquiera con la ventana vencida.
func TestVentanaVencidaSinBaseDeDatosNoConfirma(t *testing.T) {
	causa := errors.New("cloud sql no disponible")
	err := giveUpIfExpired(nil, queue.ScanPayload{ResourceID: 1}, "m", time.Now().Add(-48*time.Hour), causa)
	if !errors.Is(err, causa) {
		t.Fatalf("se esperaba la causa, llegó %v", err)
	}
}
