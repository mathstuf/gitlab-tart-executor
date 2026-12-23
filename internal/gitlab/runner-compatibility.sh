TART_EXECUTOR_INTERNAL_RUNNER=$(command -v gitlab-runner) || exit
case "$TART_EXECUTOR_INTERNAL_RUNNER" in
	/*) ;;
	*) TART_EXECUTOR_INTERNAL_RUNNER="$PWD/$TART_EXECUTOR_INTERNAL_RUNNER" ;;
esac
export TART_EXECUTOR_INTERNAL_RUNNER

# The wrapper lives only in this ephemeral VM. A private directory avoids
# replacing the installed runner or requiring elevated privileges.
TART_EXECUTOR_INTERNAL_COMPAT_DIR=$(mktemp -d) || exit
cat > "$TART_EXECUTOR_INTERNAL_COMPAT_DIR/gitlab-runner" <<'TART_EXECUTOR_RUNNER_COMPAT_EOF' || exit
#!/bin/sh

if [ "${1-}" = artifacts-uploader ]; then
	shift
	mode=option
	for argument do
		shift
		case "$mode" in
			skip) mode=option; continue ;;
			value) mode=option ;;
			positional) ;;
			option)
				case "$argument" in
					--timeout|--response-header-timeout) mode=skip; continue ;;
					--timeout=*|--response-header-timeout=*) continue ;;
					--) mode=positional ;;
					# Preserve values even when they look like a filtered flag.
					--url|--token|--id|--tls-ca-file|--tls-cert-file|--tls-key-file|\
					--path|--exclude|--name|--expire-in|--artifact-format|--artifact-type|\
					--compression-level|--transfer-meter-frequency|\
					--runner-id|--repo-url|--repo-digest|--job-name|--executor-name|\
					--runner-name|--metadata-parameter|--started-at|--ended-at|--schema-version)
						mode=value ;;
					-*) ;;
					*) mode=positional ;;
				esac
				;;
		esac
		set -- "$@" "$argument"
	done
	set -- artifacts-uploader "$@"
fi

exec "$TART_EXECUTOR_INTERNAL_RUNNER" "$@"
TART_EXECUTOR_RUNNER_COMPAT_EOF
chmod 700 "$TART_EXECUTOR_INTERNAL_COMPAT_DIR/gitlab-runner" || exit
export PATH="$TART_EXECUTOR_INTERNAL_COMPAT_DIR:$PATH"
unset TART_EXECUTOR_INTERNAL_COMPAT_DIR
