# COM Apartment Dispatch Design for Host Adapters

Status: design contract (no COM dispatcher implementation is introduced by this document)
Date: 2026-12-07

## 1. Why a Go mutex is insufficient

A mutex provides mutual exclusion; it does not provide COM apartment affinity. An Excel or Word Automation object may be owned by a single-threaded apartment (STA). Calling that object from an arbitrary goroutine, even while holding a Go mutex, can still violate COM rules. Conversely, locking an OS thread does not by itself initialize COM, pump messages, or make an object agile.

GoVBA's interpreter must remain independent of COM. The Office adapter owns COM initialization, apartment lifetime, marshaling, and dispatch policy. A future adapter for the user's existing Go Office Kernel remains a separate integration layer and must not move Office-kernel responsibilities into the VBA runtime.

## 2. Recommended STA actor

For an STA-bound Automation object, use one dedicated dispatcher per owning apartment (or per independently owned Automation session):

1. Start a dedicated goroutine and call runtime.LockOSThread before COM initialization.
2. Initialize COM on that OS thread with the chosen apartment model; record initialization success and balance it with the matching uninitialization on the same thread.
3. Keep an apartment work loop alive. Execute all calls against apartment-bound COM interfaces on that thread.
4. Pump/dispatch Windows messages as required by the COM server and the selected hosting model. A blocking channel receive alone is not a sufficient STA message loop for every Office automation scenario.
5. Marshal interface pointers when crossing apartment boundaries; never copy a raw interface pointer to another goroutine and assume it is safe.
6. On shutdown, stop accepting new work, drain or reject queued work deterministically, release COM references on the owning apartment, uninitialize COM, then unlock the OS thread.

The dispatcher must define queue capacity, backpressure, shutdown, panic recovery, and request completion semantics. A caller's context cancellation can cancel work that has not started; it cannot safely pretend to interrupt an in-flight synchronous COM call. Once a call has entered COM, wait for its actual completion and report the real result.

## 3. Keep the whole transaction on the owning apartment

If a transaction's handles contain apartment-bound COM objects, Begin, Read/ReadArray, Stage/StageArray, Commit, Rollback, and Close must all execute through the same owning dispatcher. Do not begin on one apartment and commit or release on another. Transaction handles should retain an opaque dispatcher/session identity plus apartment-owned state; the interpreter must not inspect or clone those handles.

The adapter should capture the smallest possible consistent snapshot on the STA, return detached Go values to the interpreter, execute VBA without holding workbook locks, and marshal only the final staged write set back to the STA for validation and publication. If the Host cannot provide atomic multi-location publication, the adapter must report the actual weaker guarantee and must not claim the runtime's all-or-nothing transaction contract.

## 4. Lock ordering and reentrancy

- Never hold a Go state mutex while synchronously waiting for a dispatcher request if code running on the apartment may need that mutex to complete the request.
- Never hold a workbook/document lock while invoking arbitrary VBA callbacks or user-provided Go callbacks.
- Establish and document one lock order for adapter state, transaction state, and Host object state. Avoid lock upgrades.
- Office may call back into add-ins or event sinks while servicing Automation. Treat callbacks as reentrant entry points; do not assume the STA is a non-reentrant critical section.
- A dispatcher call made recursively from its own apartment thread must not enqueue and synchronously wait on itself. Detect this case and either execute a narrowly safe inline operation or return a typed reentrancy error.
- Do not use a global transaction mutex as a substitute for apartment dispatch. The dispatcher serializes apartment-bound calls; transaction version checks still protect against changes from other actors and external Office activity.

## 5. Failure and cleanup semantics

A dispatcher request should carry an operation name, context, and completion channel/future. The caller must receive exactly one terminal result: success, definite failure, or unknown outcome. If the caller times out while a COM call is already in progress, the adapter must not report a definite failure if the server may still complete the operation. For Commit, classify such cases with `runtime.ErrHostArgumentCommitOutcomeUnknown` unless the adapter can prove no publication occurred.

COM reference release must happen on the apartment that owns the interface unless the interface was correctly marshaled or is documented agile. Failed cleanup must remain observable and retryable; do not drop a release obligation because a request timed out or the dispatcher is shutting down. Shutdown must not terminate the STA while live transaction handles or COM references remain outstanding.

## 6. Required adapter tests

Before enabling Office automation, test at least:

- Every COM operation records the same expected OS thread/apartment identity.
- Concurrent goroutines enqueue calls safely; COM calls execute serially on the STA.
- Cancellation before dequeue prevents execution; cancellation during a COM call does not fabricate cancellation of the underlying call.
- Dispatcher shutdown rejects new work and drains/finishes accepted work according to documented policy.
- A callback that re-enters the adapter does not deadlock the STA or violate transaction state.
- Commit timeout/panic is classified as unknown unless non-publication is provable.
- Release/Close failure remains retryable and is performed on the owning apartment.
- Race tests cover Go-side queue and lifecycle state; Windows integration tests cover actual COM apartment behavior.

## 7. Deliberate non-goals

This design does not implement a COM dispatcher, COM initialization helpers, message pumping, or Excel/Word object models. Those belong in the concrete Windows adapter. It also does not change the VBA interpreter's scheduling model. Any future dispatcher API should be introduced only with a concrete adapter use case and Windows tests, rather than adding an unused generic abstraction to the interpreter now.


## 8. Session and resource ownership model

A concrete Office adapter should document an ownership graph before implementing the dispatcher. A practical default is:

- **Adapter factory** owns process-level configuration and creates sessions; it does not own individual workbook COM references after transferring them to a session.
- **Automation session** owns one apartment dispatcher, its COM initialization lifetime, the root Application/Document or Workbook references, and the shutdown state.
- **Transaction** owns its snapshot, staged Go values, location descriptors, and any temporary COM references acquired specifically for that transaction. It does not own the session dispatcher.
- **Location descriptor** is a borrowed capability valid only while its owning session generation remains alive. It must not silently outlive session shutdown or workbook replacement.
- **Returned object values** need an explicit ownership rule: either detached immutable Go data, or a separately reference-counted/marshaled COM proxy with a defined release path. A raw interface pointer is never an acceptable implicit return value.

Shutdown should be a state machine, not a single boolean: Open -> Quiescing -> Draining -> Releasing -> Closed, with a Failed/NeedsCleanup state when apartment-owned releases cannot complete. Quiescing rejects new transactions; Draining waits for accepted requests and active transactions; Releasing closes workbook/document references and remaining COM objects on the owning STA; only then may COM be uninitialized and the OS thread unlocked. If cleanup fails, preserve the outstanding release obligations and keep the apartment alive for retry where possible.

Every transaction should hold a session-generation reference. Session Close must not invalidate handles while transactions are active. Conversely, transaction Close must not close the shared Application/session. A workbook replacement or reopen increments the generation so stale descriptors are rejected before dereferencing old COM handles.

A resource ownership table should be maintained in the concrete adapter source, listing acquisition site, owning scope, release operation, apartment/thread requirement, retry policy, and behavior after shutdown begins. This is particularly important for SAFEARRAYs, VARIANT-owned interfaces, event sinks, connection points, and temporary Range/Worksheet wrappers.
