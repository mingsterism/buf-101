import { create, type DescMessage, type MessageInitShape, type MessageShape } from '@bufbuild/protobuf';
import { createValidator } from '@bufbuild/protovalidate';

const validator = createValidator();

type ValidateResult<T extends DescMessage> =
	| { ok: true; value: MessageShape<T> }
	| { ok: false; error: string };

export function validate<T extends DescMessage>(
	schema: T,
	init: MessageInitShape<T>
): ValidateResult<T> {
	const msg = create(schema, init);
	const result = validator.validate(schema, msg);
	if (result.kind === 'valid') {
		return { ok: true, value: msg };
	}
	if (result.kind === 'invalid') {
		const error = result.violations.map((v) => v.message).join('; ');
		return { ok: false, error };
	}
	return { ok: false, error: 'Validation error' };
}
