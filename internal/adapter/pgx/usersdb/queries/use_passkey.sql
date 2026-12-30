UPDATE passkeys SET credential = @credential, last_used_at = now() WHERE credential_id = @credential_id;
