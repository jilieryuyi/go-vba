package interpreter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func evaluateArrayIndexExpressions(expressions []ast.Expression, evaluate func(ast.Expression) (runtime.Variant, error)) ([]int64, error) {
	if len(expressions) == 0 {
		return nil, fmt.Errorf("%w: array access requires at least one subscript", ErrUnsupportedExpression)
	}
	if evaluate == nil {
		return nil, ErrUnsupportedExpression
	}
	// Validate the complete subscript shape before evaluating any expression.
	// A malformed later dimension must not allow earlier dimensions to produce
	// observable side effects.
	for i, expression := range expressions {
		if expression == nil {
			return nil, fmt.Errorf("%w: array subscript %d is nil", ErrUnsupportedExpression, i+1)
		}
	}
	indices := make([]int64, len(expressions))
	for i, expression := range expressions {
		value, err := evaluate(expression)
		if err != nil {
			return nil, err
		}
		converted, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			return nil, fmt.Errorf("array subscript %d: %w", i+1, err)
		}
		indices[i], err = converted.Int64()
		if err != nil {
			return nil, fmt.Errorf("array subscript %d: %w", i+1, err)
		}
	}
	return indices, nil
}

func (c *EvaluationContext) evaluateArrayArguments(arguments []*ast.Argument) ([]int64, error) {
	if len(arguments) == 0 {
		return nil, fmt.Errorf("%w: array access requires at least one subscript", ErrUnsupportedArgument)
	}
	expressions := make([]ast.Expression, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil || argument.Name != "" {
			return nil, fmt.Errorf("%w: array subscript %d must be positional", ErrUnsupportedArgument, i+1)
		}
		expressions[i] = argument.Value
	}
	return evaluateArrayIndexExpressions(expressions, c.Evaluate)
}

func (c *EvaluationContext) evaluateArrayBounds(dimensions []*ast.ArrayBound) ([]runtime.ArrayBound, error) {
	if len(dimensions) == 0 {
		return nil, fmt.Errorf("%w: array bounds are empty", ErrUnsupportedStatement)
	}
	// Preflight every dimension before evaluating any bound expression. This
	// mirrors argument binding: malformed later dimensions cannot trigger
	// side effects in earlier lower/upper-bound expressions.
	for i, dimension := range dimensions {
		if dimension == nil || dimension.Upper == nil {
			return nil, fmt.Errorf("%w: invalid array dimension %d", ErrUnsupportedStatement, i+1)
		}
	}
	bounds := make([]runtime.ArrayBound, len(dimensions))
	for i, dimension := range dimensions {
		lower := int64(c.Options.Base)
		if dimension.Lower != nil {
			value, err := c.Evaluate(dimension.Lower)
			if err != nil {
				return nil, err
			}
			converted, err := runtime.Convert(value, runtime.LongKind)
			if err != nil {
				return nil, err
			}
			lower, err = converted.Int64()
			if err != nil {
				return nil, err
			}
		}
		value, err := c.Evaluate(dimension.Upper)
		if err != nil {
			return nil, err
		}
		converted, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			return nil, err
		}
		upper, err := converted.Int64()
		if err != nil {
			return nil, err
		}
		bounds[i] = runtime.ArrayBound{Lower: lower, Upper: upper}
	}
	return bounds, nil
}

// closeTransactionSnapshot releases a transaction-scoped array snapshot. A
// failed Release must stay discoverable: the snapshot still owns the
// references whose COM Release callback failed, so the obligation is handed to
// the EvaluationContext for a later Close retry. Dropping it would leave the
// reference count permanently unbalanced while the statement reports a
// transient error.
// releaseAssignmentTemporary releases an assignment right-hand-side temporary
// graph. Destinations retain their own copy, so the statement owns exactly one
// release of this graph regardless of whether the destination accepted it.
func (c *EvaluationContext) releaseAssignmentTemporary(value runtime.Variant) error {
	err := closeOwnedObjectReferencesSafely(value)
	if err == nil {
		return nil
	}
	c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(value))
	return fmt.Errorf("release assignment value temporary (retained for Close retry): %w", err)
}

func (c *EvaluationContext) closeTransactionSnapshot(value runtime.Variant, operation string) error {
	err := closeOwnedObjectReferencesSafely(value)
	if err == nil {
		return nil
	}
	c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(value))
	return fmt.Errorf("%s: release array transaction snapshot (retained for Close retry): %w", operation, err)
}

// releaseBoundArgumentValues releases the object graph held by ByVal argument
// bindings that evaluated a fresh temporary. The callee activation declares its
// own clone of every such value, so the binder owns exactly one release of the
// evaluated graph. ByRef aliases are skipped: they borrow caller storage and
// hold no acquisition of their own.
func (c *EvaluationContext) releaseBoundArgumentValues(arguments []procedureArgument) error {
	var result error
	for i := range arguments {
		argument := &arguments[i]
		if argument.cell != nil || !runtime.HasOwnedObjectReferences(argument.value) {
			continue
		}
		if err := c.closeTransactionSnapshot(argument.value, "release bound argument value"); err != nil {
			result = errors.Join(result, err)
		}
		argument.value = runtime.Variant{}
	}
	return result
}

func (c *EvaluationContext) executeReDim(statement *ast.ReDimStatement) (resultErr error) {
	if statement == nil || len(statement.Targets) == 0 {
		return ErrUnsupportedStatement
	}

	// Preflight the complete statement before evaluating any user expression.
	// In a multi-target ReDim, a malformed later target must not allow an
	// earlier target's bound expressions to run and produce side effects.
	type targetPlan struct {
		cell       *variable
		name       string
		current    runtime.Variant
		dimensions []*ast.ArrayBound
	}
	plans := make([]targetPlan, 0, len(statement.Targets))
	defer func() {
		for _, plan := range plans {
			resultErr = errors.Join(resultErr, c.closeTransactionSnapshot(plan.current, "ReDim "+plan.name))
		}
	}()
	seenCells := make(map[any]struct{}, len(statement.Targets))
	for _, target := range statement.Targets {
		if target == nil {
			return ErrUnsupportedStatement
		}
		var cell *variable
		var err error
		if target.Target != nil {
			cell, err = c.resolveLValue(target.Target)
		} else {
			cell, err = c.findVisibleVariable(target.Name)
		}
		if err != nil {
			return err
		}
		if cell == nil {
			return ErrInvalidAssignment
		}
		identity := cell.storageIdentity()
		if _, duplicate := seenCells[identity]; duplicate {
			return fmt.Errorf("%w: duplicate ReDim target %s", ErrInvalidAssignment, target.Name)
		}
		seenCells[identity] = struct{}{}
		targetName := target.Name
		if target.Target != nil && targetName == "" {
			targetName = "array target"
		}
		if cell.arrayFixed {
			return fmt.Errorf("%w: ReDim cannot resize fixed array %s", ErrInvalidAssignment, targetName)
		}
		current, err := cell.currentOwnedValue()
		if err != nil {
			return err
		}
		// Register the owned snapshot immediately. Every validation exit below
		// must release it, including invalid kinds and malformed dimensions.
		plans = append(plans, targetPlan{
			cell: cell, name: targetName, current: current, dimensions: target.Dimensions,
		})
		if current.Kind() != runtime.ArrayKind {
			return fmt.Errorf("%w: ReDim target %s is not an array", ErrInvalidAssignment, targetName)
		}
		if len(target.Dimensions) == 0 {
			return fmt.Errorf("%w: ReDim %s has no dimensions", ErrUnsupportedStatement, targetName)
		}
		// Validate dimension node shape for every target before any bound
		// expression belonging to any target is evaluated.
		for i, dimension := range target.Dimensions {
			if dimension == nil || dimension.Upper == nil {
				return fmt.Errorf("%w: invalid array dimension %d for %s", ErrUnsupportedStatement, i+1, targetName)
			}
		}
		if cell.arrayDeclared && cell.arrayRank > 0 && len(target.Dimensions) != cell.arrayRank && !cell.arrayRankMutableAlias {
			return fmt.Errorf("%w: ReDim %s has %d dimensions; declaration requires %d", ErrInvalidAssignment, targetName, len(target.Dimensions), cell.arrayRank)
		}
		plans[len(plans)-1].dimensions = target.Dimensions
	}

	type pendingResize struct {
		cell            *variable
		name            string
		previous        runtime.Variant
		resized         runtime.Variant
		stagedSnapshot  runtime.Variant
		resizedSnapshot runtime.Variant
		rank            int
	}
	pending := make([]pendingResize, 0, len(plans))
	defer func() {
		for _, item := range pending {
			resultErr = errors.Join(resultErr,
				c.closeTransactionSnapshot(item.stagedSnapshot, "ReDim "+item.name+" staged value"),
				c.closeTransactionSnapshot(item.resizedSnapshot, "ReDim "+item.name+" resized snapshot"),
			)
		}
	}()
	for _, plan := range plans {
		bounds, err := c.evaluateArrayBounds(plan.dimensions)
		if err != nil {
			return err
		}
		resized, err := plan.current.ReDim(bounds, statement.Preserve)
		if err != nil {
			return fmt.Errorf("ReDim %s: %w", plan.name, err)
		}

		// Run declaration/type normalization against an isolated copy now,
		// so an assignment error is found before the commit phase.
		staged := plan.cell.stagedCopy()
		staged.readValue = nil
		staged.writeValue = nil
		staged.value = plan.current.Clone()
		pendingObjectCleanupStart := len(staged.pendingObjectCleanup)
		pendingCloneCleanupStart := len(staged.pendingCloneCleanup)
		if assignErr := staged.assignValue(resized, ast.LetAssignment); assignErr != nil {
			// The staged cell is an isolated copy, but a failed Release during
			// its assignment still owns a real object-reference graph. Hand that
			// cleanup obligation to the live cell before discarding the stage.
			// Otherwise ReDim returns an error while silently losing the only
			// retry path for the failed snapshot cleanup.
			if pendingObjectCleanupStart < len(staged.pendingObjectCleanup) {
				plan.cell.pendingObjectCleanup = append(
					plan.cell.pendingObjectCleanup,
					staged.pendingObjectCleanup[pendingObjectCleanupStart:]...,
				)
			}
			if pendingCloneCleanupStart < len(staged.pendingCloneCleanup) {
				if plan.cell.pendingCloneCleanupSet == nil {
					plan.cell.pendingCloneCleanupSet = make(map[*runtime.PendingObjectReferenceCleanup]struct{})
				}
				for _, cleanup := range staged.pendingCloneCleanup[pendingCloneCleanupStart:] {
					if cleanup == nil {
						continue
					}
					alreadyQueued := false
					for _, queued := range plan.cell.pendingCloneCleanup {
						if queued == cleanup {
							alreadyQueued = true
							break
						}
					}
					if !alreadyQueued {
						plan.cell.pendingCloneCleanup = append(plan.cell.pendingCloneCleanup, cleanup)
					}
					plan.cell.pendingCloneCleanupSet[cleanup] = struct{}{}
				}
			}
			cleanupErr := errors.Join(
				c.closeTransactionSnapshot(resized, "ReDim "+plan.name),
				c.closeTransactionSnapshot(staged.value, "ReDim "+plan.name),
			)
			return fmt.Errorf("ReDim %s: %w", plan.name, errors.Join(assignErr, cleanupErr))
		}
		pendingValue := staged.value.Clone()
		pending = append(pending, pendingResize{
			cell: plan.cell, name: plan.name, previous: plan.current, resized: pendingValue,
			stagedSnapshot: staged.value, resizedSnapshot: resized, rank: len(bounds),
		})
	}

	committed := make([]pendingResize, 0, len(pending))
	for _, item := range pending {
		if err := item.cell.assignValue(item.resized, ast.LetAssignment); err != nil {
			// A setter may publish the value and still report a failure. Include
			// that target in reverse-order compensation before restoring earlier
			// targets, while preserving any retryable cleanup obligation carried
			// by a committed assignment error.
			if errors.Is(err, errAssignmentCommitted) {
				committed = append(committed, item)
			}
			var rollbackErr error
			for i := len(committed) - 1; i >= 0; i-- {
				if rollback := committed[i].cell.assignValue(committed[i].previous, ast.LetAssignment); rollback != nil {
					rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore %s: %w", committed[i].name, rollback))
				}
			}
			return fmt.Errorf("ReDim %s: %w", item.name, errors.Join(err, rollbackErr))
		}
		committed = append(committed, item)
	}
	// Commit declaration metadata only after every backing cell accepted its
	// new value; a failed multi-target ReDim must leave ranks untouched.
	for _, item := range pending {
		if item.cell.arrayDeclared && (item.cell.arrayRank == 0 || item.cell.arrayRankMutableAlias) {
			item.cell.arrayRank = item.rank
		}
	}
	return nil
}

func (c *EvaluationContext) executeErase(statement *ast.EraseStatement) (resultErr error) {
	if statement == nil || (len(statement.Names) == 0 && len(statement.Targets) == 0) {
		return ErrUnsupportedStatement
	}
	targets := statement.Targets
	if len(targets) == 0 {
		for _, name := range statement.Names {
			targets = append(targets, &ast.IdentifierExpression{Name: name})
		}
	}

	// Resolve and validate the complete target list before creating any
	// replacement arrays. This avoids cloning object graphs for early targets
	// when a later target makes the entire Erase statement invalid.
	type erasePlan struct {
		cell     *variable
		name     string
		previous runtime.Variant
	}
	plans := make([]erasePlan, 0, len(targets))
	defer func() {
		for _, plan := range plans {
			resultErr = errors.Join(resultErr, c.closeTransactionSnapshot(plan.previous, "Erase "+plan.name))
		}
	}()
	seenCells := make(map[any]struct{}, len(targets))
	for index, target := range targets {
		if target == nil {
			return ErrInvalidAssignment
		}
		name := "array"
		if index < len(statement.Names) && statement.Names[index] != "" {
			name = statement.Names[index]
		} else if identifier, ok := target.(*ast.IdentifierExpression); ok && identifier.Name != "" {
			name = identifier.Name
		}
		cell, err := c.resolveLValue(target)
		if err != nil {
			return err
		}
		if cell == nil {
			return ErrInvalidAssignment
		}
		identity := cell.storageIdentity()
		if _, duplicate := seenCells[identity]; duplicate {
			return fmt.Errorf("%w: duplicate Erase target %s", ErrInvalidAssignment, name)
		}
		seenCells[identity] = struct{}{}
		kind, err := cell.currentKind()
		if err != nil {
			return err
		}
		plans = append(plans, erasePlan{cell: cell, name: name})
		if kind != runtime.ArrayKind {
			return fmt.Errorf("%w: Erase target %s is not an array", ErrInvalidAssignment, name)
		}
	}

	// Only after every target is known to be a distinct array do we acquire
	// owned snapshots for staging and rollback. This keeps an invalid later
	// target from causing AddRef/Release traffic for earlier arrays.
	for index := range plans {
		previous, err := plans[index].cell.currentOwnedValue()
		if err != nil {
			return fmt.Errorf("snapshot Erase target %s: %w", plans[index].name, err)
		}
		plans[index].previous = previous
	}

	type pendingErase struct {
		cell     *variable
		name     string
		previous runtime.Variant
		cleared  runtime.Variant
	}
	pending := make([]pendingErase, 0, len(plans))
	defer func() {
		for _, item := range pending {
			resultErr = errors.Join(resultErr, c.closeTransactionSnapshot(item.cleared, "Erase "+item.name))
		}
	}()
	for _, plan := range plans {
		cleared, err := plan.previous.EraseArray(plan.cell.arrayFixed)
		if err != nil {
			return fmt.Errorf("Erase %s: %w", plan.name, err)
		}
		staged := plan.cell.stagedCopy()
		staged.readValue = nil
		staged.writeValue = nil
		staged.value = plan.previous.Clone()
		if err := staged.assignValue(cleared, ast.LetAssignment); err != nil {
			cleanupErr := errors.Join(
				c.closeTransactionSnapshot(cleared, "Erase "+plan.name),
				c.closeTransactionSnapshot(staged.value, "Erase "+plan.name),
			)
			return fmt.Errorf("Erase %s: %w", plan.name, errors.Join(err, cleanupErr))
		}
		pendingValue := staged.value.Clone()
		cleanupErr := errors.Join(
			c.closeTransactionSnapshot(cleared, "Erase "+plan.name),
			c.closeTransactionSnapshot(staged.value, "Erase "+plan.name),
		)
		if cleanupErr != nil {
			cleanupErr = errors.Join(cleanupErr, c.closeTransactionSnapshot(pendingValue, "Erase "+plan.name))
			return fmt.Errorf("Erase %s: release staged array references: %w", plan.name, cleanupErr)
		}
		pending = append(pending, pendingErase{
			cell: plan.cell, name: plan.name, previous: plan.previous, cleared: pendingValue,
		})
	}

	committed := make([]pendingErase, 0, len(pending))
	for _, item := range pending {
		if err := item.cell.assignValue(item.cleared, ast.LetAssignment); err != nil {
			if errors.Is(err, errAssignmentCommitted) {
				committed = append(committed, item)
			}
			var rollbackErr error
			for i := len(committed) - 1; i >= 0; i-- {
				if rollback := committed[i].cell.assignValue(committed[i].previous, ast.LetAssignment); rollback != nil {
					rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore %s: %w", committed[i].name, rollback))
				}
			}
			return fmt.Errorf("Erase %s: %w", item.name, errors.Join(err, rollbackErr))
		}
		committed = append(committed, item)
	}
	for _, item := range pending {
		if item.cell.arrayDeclared && !item.cell.arrayFixed {
			item.cell.arrayRank = 0
		}
	}
	return nil
}

// buildOwnedArrayResult gives the result an independent owned reference
// for each object argument, then transfers those leases into the array.
func buildOwnedArrayResult(context *EvaluationContext, values []runtime.Variant, lower int64) (runtime.Variant, error) {
	owned := make([]runtime.Variant, len(values))
	for i := range values {
		cloned, err := runtime.CloneOwnedObjectReferences(values[i])
		if err != nil {
			var cleanupErr error
			for j := i - 1; j >= 0; j-- {
				if context != nil {
					cleanupErr = errors.Join(cleanupErr, context.releaseAssignmentTemporary(owned[j]))
				} else {
					cleanupErr = errors.Join(cleanupErr, closeOwnedObjectReferencesSafely(owned[j]))
				}
			}
			return runtime.Variant{}, errors.Join(fmt.Errorf("retain Array argument %d: %w", i+1, err), cleanupErr)
		}
		owned[i] = cloned
	}
	return runtime.ArrayWithLowerBoundOwned(owned, lower), nil
}

func (c *EvaluationContext) evaluateArrayBuiltin(name string, arguments []*ast.Argument) (runtime.Variant, bool, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "array":
		// Validate the complete argument shape before evaluating any argument.
		// A malformed later argument must not allow earlier expressions to
		// produce side effects.
		for i, argument := range arguments {
			if argument == nil || argument.Value == nil || argument.Name != "" {
				return runtime.Variant{}, true, fmt.Errorf("%w: Array argument %d must be positional", ErrUnsupportedArgument, i+1)
			}
		}
		values := make([]runtime.Variant, len(arguments))
		releaseEvaluatedValues := func() error {
			var cleanupErr error
			for i := range values {
				if err := c.releaseAssignmentTemporary(values[i]); err != nil {
					cleanupErr = errors.Join(cleanupErr, err)
				}
				values[i] = runtime.Variant{}
			}
			return cleanupErr
		}
		for i, argument := range arguments {
			value, err := c.Evaluate(argument.Value)
			if err != nil {
				return runtime.Variant{}, true, errors.Join(err, releaseEvaluatedValues())
			}
			values[i] = value
		}
		// Retain each evaluated element independently, then transfer those
		// owned values into the result array without a metadata-dropping Clone.
		result, cloneErr := buildOwnedArrayResult(c, values, int64(c.Options.Base))
		cleanupErr := releaseEvaluatedValues()
		if cloneErr != nil {
			return runtime.Variant{}, true, errors.Join(cloneErr, cleanupErr)
		}
		if cleanupErr != nil {
			return runtime.Variant{}, true, errors.Join(cleanupErr, c.releaseAssignmentTemporary(result))
		}
		return result, true, nil
	case "lbound", "ubound":
		if len(arguments) < 1 || len(arguments) > 2 || arguments[0] == nil || arguments[0].Value == nil || arguments[0].Name != "" {
			return runtime.Variant{}, true, fmt.Errorf("%w: %s expects an array and optional dimension", ErrUnsupportedArgument, name)
		}
		value, err := c.Evaluate(arguments[0].Value)
		if err != nil {
			return runtime.Variant{}, true, err
		}
		bounds, err := value.ArrayBounds()
		if err != nil {
			return runtime.Variant{}, true, fmt.Errorf("%w: %s requires an array", ErrUnsupportedArgument, name)
		}
		if len(bounds) == 0 {
			return runtime.Variant{}, true, fmt.Errorf("%w: %s cannot inspect an unallocated array", ErrUnsupportedArgument, name)
		}
		dimension := int64(1)
		if len(arguments) == 2 {
			if arguments[1] == nil || arguments[1].Value == nil || arguments[1].Name != "" {
				return runtime.Variant{}, true, fmt.Errorf("%w: invalid %s dimension argument", ErrUnsupportedArgument, name)
			}
			indexValue, evalErr := c.Evaluate(arguments[1].Value)
			if evalErr != nil {
				return runtime.Variant{}, true, evalErr
			}
			converted, convertErr := runtime.Convert(indexValue, runtime.LongKind)
			if convertErr != nil {
				return runtime.Variant{}, true, convertErr
			}
			dimension, err = converted.Int64()
			if err != nil {
				return runtime.Variant{}, true, err
			}
		}
		if dimension < 1 || dimension > int64(len(bounds)) {
			return runtime.Variant{}, true, fmt.Errorf("%w: %s dimension %d is outside 1 To %d", ErrUnsupportedArgument, name, dimension, len(bounds))
		}
		bound := bounds[dimension-1].Lower
		if strings.EqualFold(name, "UBound") {
			bound = bounds[dimension-1].Upper
		}
		result, err := runtime.Convert(runtime.LongLong(bound), runtime.LongKind)
		return result, true, err
	}
	return runtime.Variant{}, false, nil
}
