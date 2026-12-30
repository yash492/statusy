/** WebAuthn in the server's JSON form, using the browser's own converters. */

export function passkeysSupported(): boolean {
	// globalThis: the name itself is missing on plain-http addresses.
	return typeof globalThis.PublicKeyCredential?.parseRequestOptionsFromJSON === 'function';
}

async function run(ceremony: () => Promise<Credential | null>): Promise<unknown> {
	try {
		const credential = (await ceremony()) as PublicKeyCredential | null;
		if (!credential) throw new Error('No passkey was chosen.');
		return credential.toJSON();
	} catch (error) {
		if (error instanceof DOMException) {
			if (error.name === 'NotAllowedError')
				throw new Error('The passkey request was cancelled.', { cause: error });
			if (error.name === 'InvalidStateError')
				throw new Error('That passkey is already added.', { cause: error });
		}
		throw error;
	}
}

export function getPasskey(options: PublicKeyCredentialRequestOptionsJSON): Promise<unknown> {
	const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options);
	return run(() => navigator.credentials.get({ publicKey }));
}

export function createPasskey(options: PublicKeyCredentialCreationOptionsJSON): Promise<unknown> {
	const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options);
	return run(() => navigator.credentials.create({ publicKey }));
}
