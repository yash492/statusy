UPDATE users SET token_hash = @hash, updated_at = now() WHERE id = @id AND type = 'api';
