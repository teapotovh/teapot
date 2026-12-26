# Metrics

Prometheus metrics can be collected from the observability endpoint on port
`8146`.

## Secrets

The alert service reads two values from a secret named `alert-secrets` in the
`app` namespace:

- `github-token`: a GitHub token with permission to create, comment on and
  close issues in the target repository.
- `ntfy-topic`: a secret ntfy topic name.

Both values must be sealed with `kubeseal`. For example:

```
$ printf %s "$GITHUB_TOKEN" | kubeseal --raw --namespace app --scope namespace-wide
$ printf %s "$NTFY_TOPIC" | kubeseal --raw --namespace app --scope namespace-wide
```

Create `deploy/app/alert/secret.yaml` and add it to the `resources` list in
`deploy/app/alert/kustomization.yaml`:

```yaml
apiVersion: bitnami.com/v1alpha1
kind: SealedSecret
metadata:
  name: secrets
  annotations:
    sealedsecrets.bitnami.com/namespace-wide: "true"
spec:
  encryptedData:
    github-token: <encrypted github token>
    ntfy-topic: <encrypted ntfy topic>
```

The `alert-` name prefix turns the `secrets` resource into the `alert-secrets`
secret referenced by the deployment.

## Alertmanager

Point an Alertmanager webhook receiver at:

```
https://alerts.teapot.ovh/alertmanager/webhook
```

Set `send_resolved: true` on the receiver so that resolved alerts close their
GitHub issue.
