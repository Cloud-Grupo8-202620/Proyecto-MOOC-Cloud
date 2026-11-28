// Package scanner contiene la tarea de escaneo antimalware (media.scan). La
// ejecuta la Cloud Function de segunda generación disparada por Pub/Sub; el
// worker de Cloud Run ya no la procesa.
package scanner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"

	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/courses"
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/queue"
	"github.com/DiegoMunevar2007/Proyecto-1-Cloud.git/storage"
	"gorm.io/gorm"
)

// permanentError distingue un fallo que no se arregla reintentando (payload
// inválido, recurso eliminado) de uno transitorio (ClamAV, PostgreSQL, S3).
type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

// Permanent marca un error como no reintentable: el disparador lo confirma.
func Permanent(err error) error { return permanentError{err: err} }

// IsPermanent indica si el error no debe reintentarse.
func IsPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

// ObjectStore es la parte de Cloud Storage que usa el escaneo.
type ObjectStore interface {
	Open(ctx context.Context, bucket, objectKey string) (io.ReadCloser, error)
	DeleteFile(bucket, objectKey string) error
}

// TranscodeQueue publica el transcode que sigue a un escaneo limpio.
type TranscodeQueue interface {
	EnqueueTranscode(ctx context.Context, p queue.TranscodePayload, idempotencyKey string) (string, error)
}

// Scan analiza un contenido; la implementación real habla con clamd por TCP.
type Scan func(ctx context.Context, host string, content io.Reader) (infected bool, virus string, err error)

// Service ejecuta la tarea media.scan.
type Service struct {
	DB       *gorm.DB
	Store    ObjectStore
	Queue    TranscodeQueue
	ClamHost string
	// Scan es sustituible en pruebas; por defecto usa ScanStream (clamd).
	Scan Scan
}

// Handle verifica el original con ClamAV y, si está limpio y es multimedia,
// publica el transcode. Fail-closed: sin clamd devuelve un error transitorio y
// el disparador reintenta; nada infectado llega a publicarse.
//
// Es idempotente por el estado del recurso: una reentrega de un archivo ya
// limpio solo reencadena el transcode (que a su vez es idempotente) y una de
// uno infectado no hace nada; no vuelve a descargar ni a escanear.
func (s *Service) Handle(ctx context.Context, p queue.ScanPayload) error {
	if p.ResourceID == 0 || p.ObjectKey == "" {
		return Permanent(fmt.Errorf("payload incompleto"))
	}

	var r courses.Resource
	if err := s.DB.First(&r, p.ResourceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Permanent(fmt.Errorf("recurso %d no encontrado: %w", p.ResourceID, err))
		}
		return fmt.Errorf("leer recurso %d: %w", p.ResourceID, err)
	}

	switch r.ScanStatus {
	case courses.ScanClean:
		return s.enqueueTranscodeIfMedia(ctx, &r, p.TranscodeKey)
	case courses.ScanInfected:
		return nil
	}

	// El original va de Cloud Storage a clamd sin pasar por disco: en una función
	// /tmp consume memoria y las cargas llegan a 2 GiB.
	original, err := s.Store.Open(ctx, storage.BucketOriginals, p.ObjectKey)
	if err != nil {
		return fmt.Errorf("abrir original: %w", err)
	}
	defer original.Close()

	scan := s.Scan
	if scan == nil {
		scan = ScanStream
	}
	infected, virus, err := scan(ctx, s.ClamHost, original)
	if err != nil {
		return fmt.Errorf("clamav: %w", err)
	}
	if infected {
		// Cuarentena: el objeto se elimina, el recurso queda marcado.
		_ = s.Store.DeleteFile(storage.BucketOriginals, p.ObjectKey)
		if err := s.DB.Model(&r).Updates(map[string]interface{}{
			"scan_status":       courses.ScanInfected,
			"processing_status": courses.ProcessingFailed,
		}).Error; err != nil {
			return fmt.Errorf("persistir cuarentena: %w", err)
		}
		log.Printf("scanfn: recurso %d INFECTADO (%s), objeto eliminado", r.ID, virus)
		return nil
	}

	if err := s.DB.Model(&r).Update("scan_status", courses.ScanClean).Error; err != nil {
		return fmt.Errorf("persistir scan limpio: %w", err)
	}
	log.Printf("scanfn: recurso %d limpio, scan ok", r.ID)
	return s.enqueueTranscodeIfMedia(ctx, &r, p.TranscodeKey)
}

// MarkFailed deja el recurso como fallido cuando el evento ya no se puede
// reintentar (agotó su ventana). Equivale al dead-letter del worker. No degrada
// un recurso ya listo ni borra un veredicto de ClamAV ya persistido.
func (s *Service) MarkFailed(id uint) error {
	if id == 0 {
		return nil
	}
	return s.DB.Model(&courses.Resource{}).
		Where("id = ? AND processing_status <> ?", id, courses.ProcessingReady).
		Updates(map[string]interface{}{
			"processing_status": courses.ProcessingFailed,
			"scan_status": gorm.Expr("CASE WHEN scan_status = ? THEN ? ELSE scan_status END",
				courses.ScanPending, courses.ScanFailed),
		}).Error
}

// enqueueTranscodeIfMedia encadena el transcode solo para video/audio.
// La reentrega del transcode es idempotente por el estado del recurso.
func (s *Service) enqueueTranscodeIfMedia(ctx context.Context, r *courses.Resource, transcodeKey string) error {
	if !courses.IsMediaType(r.Type) {
		return nil
	}
	if s.Queue == nil {
		return fmt.Errorf("publicador de Pub/Sub no configurado")
	}
	if transcodeKey == "" {
		transcodeKey = "transcode-" + r.StableID
	}
	_, err := s.Queue.EnqueueTranscode(ctx, queue.TranscodePayload{
		ResourceID:     r.ID,
		ObjectKey:      r.ObjectKey,
		MimeType:       r.MimeType,
		IdempotencyKey: transcodeKey,
	}, transcodeKey)
	return err
}
