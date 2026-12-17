# Backend `.env` Secrets & Setup Guide

> **SECURITY WARNING — DO NOT COMMIT THIS FILE TO GIT**
>
> This document contains live/shared development secrets. It is ignored by `.gitignore` (`*.md`), and **must never be force-added (`git add -f`) or pushed to GitHub**. Share it with teammates only through a password manager or encrypted internal channel.

## Quick Setup

1. Create a file named `.env` in the root of `Driver-Conductor-app-backend/`.
2. Paste the template below into `.env`.
3. Fill in any empty third-party dashboard keys (Cloudinary, OneSignal, PAYable) if you need those integrations locally.
4. Start the backend (`go run ./cmd/server`).

---

## Copy-Paste `.env` Contents

```env
# ============================================================================
# Database Configuration (Supabase PostgreSQL)
# ============================================================================
DATABASE_URL=postgresql://postgres.pttatcukzpceljcrwehk:KQ95tJUYdFX251VR@aws-1-us-east-1.pooler.supabase.com:5432/postgres?sslmode=require
DATABASE_MAX_CONNECTIONS=10
DATABASE_MAX_IDLE_CONNECTIONS=5
DATABASE_CONN_MAX_LIFETIME=300

# ============================================================================
# JWT & Encryption Configuration
# ============================================================================
# 256-bit (32-byte hex) keys
# Tip: You can generate new local JWT keys with `openssl rand -hex 32`.
# Keep ENCRYPTION_KEY consistent across devs sharing the same database so
# encrypted columns (e.g., bank details) can be decrypted by all instances.
JWT_SECRET=02623a564478cbb841ede306dfe73e9088bb6a4e7bb2ecff7b8030b0baa2d96b
JWT_REFRESH_SECRET=485ec559cb5b94671dd2766024990bf8a9408ff9a7acc77e13ce28a4d0f804ea
JWT_ACCESS_TOKEN_EXPIRY=3600
JWT_REFRESH_TOKEN_EXPIRY=604800

ENCRYPTION_KEY=52221068b12edcc3ca96a403fcf79f3ca0f3e0c5f3a23b918052b20842f14cee

# ============================================================================
# Application Configuration
# ============================================================================
PORT=8080
ENVIRONMENT=development
LOG_LEVEL=debug
GIN_MODE=debug

# ============================================================================
# Dialog SMS Gateway Configuration
# ============================================================================
# "dev" returns OTP in API response (no SMS sent); "production" sends real SMS
SMS_MODE=dev
# "api_v2" or "url"
DIALOG_SMS_METHOD=api_v2
DIALOG_SMS_API_URL=https://e-sms.dialog.lk/api/v2
DIALOG_SMS_USERNAME=kanchanadesilva
DIALOG_SMS_PASSWORD=Dialog@123
DIALOG_SMS_MASK=KanchTest
DIALOG_SMS_ESMSQK=
# Legacy / fallback SMS fields
DIALOG_SMS_API_KEY=
DIALOG_SMS_SENDER_ID=SmartTransit

# Android SMS Auto-Read App Signature Hashes
DRIVER_APP_HASH=Yhr+pPC1+tw
PASSENGER_APP_HASH=P4m/VJkG0UX

# ============================================================================
# OTP Configuration
# ============================================================================
OTP_LENGTH=6
OTP_EXPIRY_MINUTES=5
OTP_MAX_ATTEMPTS=3
OTP_RATE_LIMIT=3
OTP_RATE_WINDOW_MINUTES=10

# ============================================================================
# Rate Limiting & Security
# ============================================================================
RATE_LIMIT_REQUESTS=100
RATE_LIMIT_WINDOW_SECONDS=60
BCRYPT_COST=12
ENABLE_REQUEST_LOGGING=true
ENABLE_AUDIT_LOGGING=true

# ============================================================================
# CORS Configuration
# ============================================================================
CORS_ALLOWED_ORIGINS=*
CORS_ALLOWED_METHODS=GET,POST,PUT,DELETE,OPTIONS
CORS_ALLOWED_HEADERS=Content-Type,Authorization

# ============================================================================
# PAYable IPG (Payment Gateway)
# ============================================================================
PAYABLE_ENVIRONMENT=sandbox
PAYABLE_MERCHANT_KEY=
PAYABLE_MERCHANT_TOKEN=
PAYABLE_LOGO_URL=
PAYABLE_RETURN_URL=
PAYABLE_WEBHOOK_URL=

# ============================================================================
# PayHere (Payouts & Transactions)
# ============================================================================
PAYHERE_ENV=sandbox
PAYHERE_BASE_URL=https://sandbox.payhere.lk
PAYHERE_MERCHANT_ID=1237200
PAYHERE_MERCHANT_SECRET=MjM2MzMzNjQzODMwMjI2MDgwMDIyMTE3OTEwNDA1NTU1ODkzMTg

# ============================================================================
# Cloudinary (Image Storage)
# ============================================================================
# Format: cloudinary://<api_key>:<api_secret>@xi0hyrpp
CLOUDINARY_URL=

# ============================================================================
# OneSignal (Push Notifications)
# ============================================================================
ONESIGNAL_APP_ID=
ONESIGNAL_REST_API_KEY=
```

---

## Variable Reference & Notes

| Group | Required to Boot? | Where to Obtain / Notes |
| --- | --- | --- |
| `DATABASE_URL` | **Yes** | Shared Supabase PostgreSQL pooler URI (`sslmode=require`). |
| `JWT_SECRET`, `JWT_REFRESH_SECRET` | **Yes** | 32-byte hex/random strings (`openssl rand -hex 32`). |
| `ENCRYPTION_KEY` | For encrypted DB fields | 32-byte raw, hex (64 chars), or base64 key for AES-256-GCM. |
| `SMS_MODE`, `DIALOG_SMS_*` | Only if `SMS_MODE=production` | Keep `SMS_MODE=dev` locally so OTPs return in API responses without sending SMS. Set `DIALOG_SMS_ESMSQK` if using `DIALOG_SMS_METHOD=url`. |
| `PAYHERE_*` | For wallet payouts | Pre-filled with PayHere sandbox merchant credentials. |
| `PAYABLE_*` | For booking payments | Obtain from PAYable merchant portal / Choreo env config (runs in placeholder mode if empty). |
| `CLOUDINARY_URL` | For image uploads | Obtain API key & secret from Cloudinary dashboard (`cloud_name`: `xi0hyrpp`). |
| `ONESIGNAL_APP_ID`, `ONESIGNAL_REST_API_KEY` | For push notifications | Obtain from OneSignal App Settings -> Keys & IDs. |
