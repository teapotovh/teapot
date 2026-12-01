package ldap

import (
	"context"
	"time"

	"github.com/go-ldap/ldap/v3"
	"go.opentelemetry.io/otel/attribute"

	"github.com/teapotovh/teapot/lib/observability"
)

func bind(ctx context.Context, metrics *metrics, conn *ldap.Conn, username, password string) (err error) {
	_, span := observability.TracerFromContext(ctx).Start(ctx, "ldap.bind")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("username", username))

	start := time.Now()

	req := &ldap.SimpleBindRequest{
		Username:           username,
		Password:           password,
		AllowEmptyPassword: false,
		Controls:           TraceControlsFromContext(ctx),
	}
	_, err = conn.SimpleBind(req)

	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	metrics.observeOperation(metricsOperationBind, status, time.Since(start))

	return err
}

func search(
	ctx context.Context,
	metrics *metrics,
	conn *ldap.Conn,
	searchRequest *ldap.SearchRequest,
) (result *ldap.SearchResult, err error) {
	_, span := observability.TracerFromContext(ctx).Start(ctx, "ldap.search")
	defer func() { observability.SpanEnd(span, err) }()

	start := time.Now()

	searchRequest.Controls = append(searchRequest.Controls, TraceControlsFromContext(ctx)...)
	res, err := conn.Search(searchRequest)

	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	metrics.observeOperation(metricsOperationSearch, status, time.Since(start))

	return res, err
}

func add(
	ctx context.Context,
	metrics *metrics,
	conn *ldap.Conn,
	addRequest *ldap.AddRequest,
) (err error) {
	_, span := observability.TracerFromContext(ctx).Start(ctx, "ldap.add")
	defer func() { observability.SpanEnd(span, err) }()

	start := time.Now()

	addRequest.Controls = append(addRequest.Controls, TraceControlsFromContext(ctx)...)
	err = conn.Add(addRequest)

	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	metrics.observeOperation(metricsOperationAdd, status, time.Since(start))

	return err
}

func modify(
	ctx context.Context,
	metrics *metrics,
	conn *ldap.Conn,
	modifyRequest *ldap.ModifyRequest,
) (err error) {
	_, span := observability.TracerFromContext(ctx).Start(ctx, "ldap.modify")
	defer func() { observability.SpanEnd(span, err) }()

	start := time.Now()

	modifyRequest.Controls = append(modifyRequest.Controls, TraceControlsFromContext(ctx)...)
	err = conn.Modify(modifyRequest)

	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	metrics.observeOperation(metricsOperationModify, status, time.Since(start))

	return err
}

func passwd(
	metrics *metrics,
	conn *ldap.Conn,
	passwordModifyRequest *ldap.PasswordModifyRequest,
) (res *ldap.PasswordModifyResult, err error) {
	start := time.Now()

	res, err = conn.PasswordModify(passwordModifyRequest)

	status := metricsStatusSuccess
	if err != nil {
		status = metricsStatusError
	}

	metrics.observeOperation(metricsOperationPasswd, status, time.Since(start))

	return res, err
}
