package vyzorix

// MFAStatusResult.
#MFAStatusResult: {
        mfa_enabled: bool
        required_by_org: bool
        required_for_instance_admin: bool
        enrolled_at?: int64
        last_verified_at?: int64
        backup_codes_remaining: int
        method: string
}

// MFAEnrollResult.
#MFAEnrollResult: {
        enrollment_id: string
        secret: string
        uri: string
        expires_at: int64
}

// MFAVerifySetupRequest.
#MFAVerifySetupRequest: {
        enrollment_id: string
        code: string
}

// MFAVerifySetupResult.
#MFAVerifySetupResult: {
        enabled: bool
        backup_codes: [...string]
        enrolled_at: int64
}

// MFADisableRequest.
#MFADisableRequest: {
        code?: string
        backup_code?: string
}

// MFABackupCodeRequest.
#MFABackupCodeRequest: {
        code: string
}

// MFABackupCodeResult.
#MFABackupCodeResult: {
        valid: bool
}

// MFARegenerateRequest.
#MFARegenerateRequest: {
        code: string
}

// MFARegenerateResult.
#MFARegenerateResult: {
        backup_codes: [...string]
}

// MFAVerifyRequest.
#MFAVerifyRequest: {
        challenge_token: string
        code: string
}

// MFAVerifyResult.
#MFAVerifyResult: {
        session_id: string
        access_token: string
        refresh_token: string
        signing_key: string
        user: #MFAUser
        expires_at: int64
        success: bool
}

// MFAUser.
#MFAUser: {
        id: string
        email: string
        name: string
        role: string
        mfa_enabled: bool
}

// MFAVerifiedResult.
#MFAVerifiedResult: {
        verified: bool
}
