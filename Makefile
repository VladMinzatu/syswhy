IMAGE ?= syswhy:dev
IT_IMAGE ?= syswhy:integration

# What eBPF diagnostics need from the host. The host's root at HOST_ROOT
# gives IG the container runtime's socket and binaries, as IG documents for
# running in a container.
RUN_FLAGS = --privileged --pid=host \
	-v /:/host -e HOST_ROOT=/host \
	-v /sys/fs/bpf:/sys/fs/bpf \
	-v /sys/kernel/debug:/sys/kernel/debug \
	-v /sys/kernel/tracing:/sys/kernel/tracing

.PHONY: test test-integration build run

test:
	docker build --target test --output type=cacheonly .

# Runs against the real kernel, as `make run` would. Pulls gadgets from ghcr.io.
test-integration:
	docker build --target integration -t $(IT_IMAGE) .
	docker run --rm $(RUN_FLAGS) $(IT_IMAGE)

build:
	docker build --target runtime -t $(IMAGE) .

run: build
	docker run --rm -it $(RUN_FLAGS) $(IMAGE)
