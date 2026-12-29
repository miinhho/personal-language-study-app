package relay

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"google.golang.org/api/fcm/v1"
	"google.golang.org/api/option"
)

func hintsEnabled(project string) bool {
	return os.Getenv("STUDY_FCM") == "1" && os.Getenv("FIRESTORE_EMULATOR_HOST") == "" &&
		project != "" && project == strings.TrimSpace(project) && !strings.HasPrefix(project, "demo-") &&
		!strings.ContainsAny(project, "/*")
}

// SendHint returns the FCM receipt. Only the Firestore ACK confirms device sync.
func SendHint(ctx context.Context, project string) (string, error) {
	if !hintsEnabled(project) {
		return "", errors.New("FCM requires STUDY_FCM=1 and a production project without an emulator")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	service, err := fcm.NewService(ctx, option.WithScopes(fcm.FirebaseMessagingScope))
	if err != nil {
		return "", err
	}
	return sendHint(ctx, service, project)
}

func sendHint(ctx context.Context, service *fcm.Service, project string) (string, error) {
	// Anyone can subscribe to this topic. Never include owner or lesson data.
	receipt, err := service.Projects.Messages.Send("projects/"+project, &fcm.SendMessageRequest{
		Message: &fcm.Message{
			Topic:   "sync",
			Data:    map[string]string{"sync": "1"},
			Android: &fcm.AndroidConfig{CollapseKey: "sync"},
		},
	}).Context(ctx).Do()
	if err != nil {
		return "", err
	}
	if receipt == nil || receipt.Name == "" {
		return "", errors.New("FCM returned no message ID")
	}
	return receipt.Name, nil
}
