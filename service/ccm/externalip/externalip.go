package externalip

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/cenkalti/backoff/v5"
	v1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/teapotovh/teapot/lib/controllerruntime"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/ccm"
)

var (
	ErrInvalidResponseCode = errors.New("invalid response code")
)

type ExternalIPConfig struct {
	Server     string
	RetryDelay time.Duration
	MaxRetries uint64
	Interval   time.Duration
}

// ExternalIP reconciles the external IP address of the local node.
type ExternalIP struct {
	externalIP netip.Addr
	logger     *slog.Logger
	ccm        *ccm.CCM
	client     client.Client
	httpClient http.Client
	server     string
	retryDelay time.Duration
	maxRetries uint64
	interval   time.Duration
	lastFetch  time.Time
}

func NewExternalIP(ccm *ccm.CCM, config ExternalIPConfig, logger *slog.Logger) *ExternalIP {
	return &ExternalIP{
		logger: logger,
		ccm:    ccm,

		server:     config.Server,
		retryDelay: config.RetryDelay,
		maxRetries: config.MaxRetries,
		interval:   config.Interval,
	}
}

func (eip *ExternalIP) Register(mgr ctrl.Manager) error {
	eip.client = mgr.GetClient()

	err := ctrl.NewControllerManagedBy(mgr).
		Named("teapot-ccm-externalip").
		For(&v1.Node{}, builder.WithPredicates(ccm.NodePredicate(eip.ccm.Node()))).
		Complete(reconcile.AsReconciler(eip.client, eip))
	if err != nil {
		return fmt.Errorf("error while setting up external ip controller: %w", err)
	}

	return nil
}

// Reconcile implements reconcile.ObjectReconciler.
func (eip *ExternalIP) Reconcile(ctx context.Context, node *v1.Node) (result reconcile.Result, err error) {
	ctx = wideevent.WithLogger(ctx, eip.logger)

	ctx, we, handle := wideevent.Start[ExternalIPWideEvent](ctx, "ExternalIP.Reconcile")
	defer func() { handle.End(err) }()

	we.Node = node.Name

	// Keep the external IP already stored on the node during restarts and
	// rollouts. This avoids clearing working node addresses before a new IP is
	// fetched.
	if !eip.externalIP.IsValid() {
		if ip, ok := ccm.NodeAddress(node, v1.NodeExternalIP); ok {
			eip.externalIP = ip
			eip.lastFetch = time.Now()
		}
	}

	if !eip.externalIP.IsValid() || time.Since(eip.lastFetch) >= eip.interval {
		publicIP, fetchErr := eip.fetchPublicIP(ctx)
		if fetchErr != nil {
			return reconcile.Result{}, fmt.Errorf("error while fetching public IP: %w", fetchErr)
		}

		eip.externalIP = publicIP
		eip.lastFetch = time.Now()
		we.Fetched = true
	}

	we.IP = eip.externalIP.String()

	original := node.DeepCopy()

	changed := ccm.SetNodeAddress(node, v1.NodeHostName, node.Name)
	if ccm.SetNodeAddress(node, v1.NodeExternalIP, eip.externalIP.String()) {
		changed = true
	}

	if changed {
		patch := client.MergeFromWithOptions(original, client.MergeFromWithOptimisticLock{})
		if err := eip.client.Status().Patch(ctx, node, patch); err != nil {
			return reconcile.Result{}, fmt.Errorf(
				"error while updating node %q external IP: %w",
				node.Name,
				err,
			)
		}

		we.Updated = true
	}

	return reconcile.Result{RequeueAfter: max(eip.interval-time.Since(eip.lastFetch), 0)}, nil
}

func (eip *ExternalIP) fetchPublicIP(ctx context.Context) (netip.Addr, error) {
	f := func() (addr netip.Addr, err error) {
		defer func() {
			if err != nil {
				eip.logger.Warn("failed to fetch public IP address", "err", err)
			}
		}()

		req, err := http.NewRequest(http.MethodGet, eip.server, nil)
		if err != nil {
			return addr, fmt.Errorf("error creating request: %w", err)
		}

		resp, err := eip.httpClient.Do(req.WithContext(ctx))
		if err != nil {
			return addr, fmt.Errorf("error performing request: %w", err)
		}

		defer func() {
			if e := resp.Body.Close(); e != nil {
				err = fmt.Errorf("error while closing request body: %w", e)
			}
		}()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return addr, fmt.Errorf("error reading response body: %w", err)
		}

		if resp.StatusCode != http.StatusOK {
			return addr, fmt.Errorf(
				"error in response (code: %d, body: %s): %w",
				resp.StatusCode,
				string(body),
				ErrInvalidResponseCode,
			)
		}

		addr, err = netip.ParseAddr(string(body))
		if err != nil {
			return addr, fmt.Errorf("error parsing IP address from response: %w", err)
		}

		return addr, nil
	}

	expoBackoff := backoff.NewExponentialBackOff()
	expoBackoff.InitialInterval = eip.retryDelay
	expoBackoff.Multiplier = 2

	return backoff.Retry(ctx, f, backoff.WithMaxTries(uint(eip.maxRetries)), backoff.WithBackOff(expoBackoff))
}

// Ensure *ExternalIP implements controllerruntime.Controller.
var _ controllerruntime.Controller = (*ExternalIP)(nil)
