-- 014_guest_profile_asm.sql: the ASM workbook (Luật Cư trú 68/2020 Điều 30) needs
-- 15 columns, but a check-in only stored name + CCCD, so 9 of them exported blank.
-- The CCCD QR already carries date of birth, gender, permanent address and issue date, so those
-- four now travel with the check-in and are stored in ONE AES-256-GCM blob (guest_profile_enc)
-- under its own AAD purpose (villasync:guestprofile:<version>) — a CCCD blob can never be opened
-- as a profile, nor the other way round. Nothing here stores an image: Zero-Image is unchanged.
-- Both columns are nullable: rows checked in before this migration keep exporting those cells
-- blank, and a manual (no-QR) check-in still sends only name + CCCD.
-- properties.address is the stay's own address: ASM column 11 ("Địa chỉ hiện tại") is where the
-- guest is staying, not where they are registered (column 10).

BEGIN;

ALTER TABLE bookings
    ADD COLUMN guest_profile_enc BYTEA
        CHECK (guest_profile_enc IS NULL OR octet_length(guest_profile_enc) BETWEEN 29 AND 1024);

ALTER TABLE properties
    ADD COLUMN address TEXT
        CHECK (address IS NULL OR char_length(address) BETWEEN 1 AND 300);

COMMIT;
