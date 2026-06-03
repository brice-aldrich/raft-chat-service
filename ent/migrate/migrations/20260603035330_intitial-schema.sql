-- Create "messages" table
CREATE TABLE `messages` (
  `id` integer NOT NULL PRIMARY KEY AUTOINCREMENT,
  `uuid` uuid NOT NULL,
  `name` text NOT NULL,
  `content` text NOT NULL,
  `created_at` datetime NOT NULL,
  `room_messages` integer NOT NULL,
  CONSTRAINT `messages_rooms_messages` FOREIGN KEY (`room_messages`) REFERENCES `rooms` (`id`) ON UPDATE NO ACTION ON DELETE NO ACTION
);
-- Create index "messages_uuid_key" to table: "messages"
CREATE UNIQUE INDEX `messages_uuid_key` ON `messages` (`uuid`);
-- Create index "message_uuid" to table: "messages"
CREATE INDEX `message_uuid` ON `messages` (`uuid`);
-- Create "rooms" table
CREATE TABLE `rooms` (
  `id` integer NOT NULL PRIMARY KEY AUTOINCREMENT,
  `uuid` uuid NOT NULL,
  `name` text NOT NULL,
  `description` text NULL,
  `created_at` datetime NOT NULL
);
-- Create index "rooms_uuid_key" to table: "rooms"
CREATE UNIQUE INDEX `rooms_uuid_key` ON `rooms` (`uuid`);
-- Create index "rooms_name_key" to table: "rooms"
CREATE UNIQUE INDEX `rooms_name_key` ON `rooms` (`name`);
-- Create index "room_uuid" to table: "rooms"
CREATE INDEX `room_uuid` ON `rooms` (`uuid`);
