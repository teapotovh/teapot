package local

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/fs"
	fsutil "github.com/teapotovh/teapot/lib/fs/util"
	"github.com/teapotovh/teapot/lib/wideevent"
	tnet "github.com/teapotovh/teapot/service/net"
)

const (
	KeyFilename = "wireguard.key"
	DirPerm     = os.FileMode(0o0750)
	KeyPerm     = os.FileMode(0o0660)
)

type LocalConfig struct {
	Path string
}

type Local struct {
	net    *tnet.Net
	logger *slog.Logger
	key    wgtypes.Key
	client client.Client
}

func NewLocal(net *tnet.Net, fs fs.FS, config LocalConfig, logger *slog.Logger) (*Local, error) {
	key, err := loadKey(fs, config.Path, net.Node(), logger)
	if err != nil {
		return nil, fmt.Errorf("error while loading local wireguard key: %w", err)
	}

	return &Local{
		net:    net,
		logger: logger,
		key:    key,
	}, nil
}

func (l *Local) PrivateKey() wgtypes.Key {
	return l.key
}

func (l *Local) Register(mgr ctrl.Manager) error {
	l.client = mgr.GetClient()

	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-net-local").
		For(&v1.Node{}, builder.WithPredicates(tnet.NodePredicate(l.net.Node()))).
		Complete(reconcile.AsReconciler(l.client, l))
	if err != nil {
		return fmt.Errorf("error while setting up local node controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.ObjectReconciler.
func (l *Local) Reconcile(ctx context.Context, node *v1.Node) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, l.logger)

	ctx, we, handle := wideevent.Start[LocalWideEvent](ctx, "Local.Reconcile")
	defer func() { handle.End(err) }()

	publicKey := l.key.PublicKey().String()
	we.Node = node.Name
	we.PublicKey = publicKey

	if node.Annotations[tnet.AnnotationPublicKey] == publicKey {
		return reconcile.Result{}, nil
	}

	we.KeyDiffers = true

	patch := client.MergeFromWithOptions(node.DeepCopy(), client.MergeFromWithOptimisticLock{})
	if node.Annotations == nil {
		node.Annotations = make(map[string]string)
	}

	node.Annotations[tnet.AnnotationPublicKey] = publicKey

	if err := l.client.Patch(ctx, node, patch); err != nil {
		return reconcile.Result{}, fmt.Errorf(
			"error while storing public key in node %q annotation: %w",
			node.Name,
			err,
		)
	}

	we.KeyUpdated = true

	return reconcile.Result{}, nil
}

func loadKey(fs fs.FS, path, node string, logger *slog.Logger) (key wgtypes.Key, err error) {
	ctx := wideevent.WithLogger(context.Background(), logger)

	_, we, handle := wideevent.Start[LoadKeyWideEvent](ctx, "LoadKey")
	defer func() { handle.End(err) }()

	we.Node = node

	path = filepath.Clean(path)
	if err := fs.MkdirAll(path, DirPerm); err != nil {
		return wgtypes.Key{}, fmt.Errorf("error while ensuring local state directory exists: %w", err)
	}

	keyPath := filepath.Join(path, KeyFilename)

	key, loadErr := getKey(fs, keyPath)
	if loadErr != nil {
		we.KeyGenerated = true
		we.LoadError = loadErr.Error()

		key, err = wgtypes.GeneratePrivateKey()
		if err != nil {
			return wgtypes.Key{}, fmt.Errorf("error while generating wireguard key for local node: %w", err)
		}

		if err := storeKey(fs, keyPath, key); err != nil {
			return wgtypes.Key{}, fmt.Errorf("error while storing wireguard key for local node: %w", err)
		}
	}

	we.PublicKey = key.PublicKey().String()

	return key, nil
}

func getKey(fs fs.Read, path string) (wgtypes.Key, error) {
	encodedKey, err := fsutil.ReadFile(fs, path)
	if err != nil {
		return wgtypes.Key{}, fmt.Errorf("error while reading key file from filesystem: %w", err)
	}

	key, err := wgtypes.ParseKey(string(encodedKey))
	if err != nil {
		return wgtypes.Key{}, fmt.Errorf("error while parsing private key: %w", err)
	}

	return key, nil
}

func storeKey(fs fs.Write, path string, key wgtypes.Key) error {
	encodedKey := key.String()

	err := fsutil.WriteFile(fs, path, []byte(encodedKey), KeyPerm)
	if err != nil {
		return fmt.Errorf("error while writing wireguard key to filesystem: %w", err)
	}

	return nil
}

// Ensure *Local implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*Local)(nil)
