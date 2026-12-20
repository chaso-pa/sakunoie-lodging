-- CreateTable
CREATE TABLE `passport_image_uploads` (
    `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `public_id` CHAR(36) NOT NULL,
    `guest_id` BIGINT UNSIGNED NOT NULL,
    `sequence` INTEGER UNSIGNED NOT NULL,
    `storage_path` VARCHAR(1024) NOT NULL,
    `ticket_expires_at` DATETIME(6) NOT NULL,
    `completed_at` DATETIME(6) NULL,
    `byte_size` BIGINT UNSIGNED NULL,
    `sha256` CHAR(64) NULL,
    `created_at` DATETIME(6) NOT NULL,
    `updated_at` DATETIME(6) NOT NULL,

    UNIQUE INDEX `public_id`(`public_id`),
    UNIQUE INDEX `uq_passport_image_guest_sequence`(`guest_id`, `sequence`),
    PRIMARY KEY (`id`)
) DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- AddForeignKey
ALTER TABLE `passport_image_uploads` ADD CONSTRAINT `fk_passport_image_guest` FOREIGN KEY (`guest_id`) REFERENCES `guests`(`id`) ON DELETE RESTRICT ON UPDATE RESTRICT;

