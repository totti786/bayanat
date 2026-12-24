-- Lines keep the order they were entered in.
ALTER TABLE "LineItem" ADD COLUMN "position" INTEGER NOT NULL DEFAULT 0;
UPDATE "LineItem" SET "position" = (
    SELECT count(*) FROM "LineItem" p WHERE p."invoiceId" = "LineItem"."invoiceId" AND p.rowid < "LineItem".rowid
);

ALTER TABLE "Organization" ADD COLUMN "defaultLang" TEXT NOT NULL DEFAULT 'en';
ALTER TABLE "Organization" ADD COLUMN "amountInWords" BOOLEAN NOT NULL DEFAULT false;

-- Logos used to live in the container's file system and were lost on rebuild.
CREATE TABLE "Logo" (
    "orgId" TEXT NOT NULL PRIMARY KEY REFERENCES "Organization" ("id") ON DELETE CASCADE,
    "data" BLOB NOT NULL,
    "updatedAt" DATETIME NOT NULL
);

-- Generated secrets and cached exchange rates.
CREATE TABLE "Setting" (
    "key" TEXT NOT NULL PRIMARY KEY,
    "value" TEXT NOT NULL
);

CREATE INDEX "Invoice_orgId_createdAt_idx" ON "Invoice" ("orgId", "createdAt");
CREATE INDEX "Invoice_orgId_status_idx" ON "Invoice" ("orgId", "status");
CREATE INDEX "Invoice_orgId_number_idx" ON "Invoice" ("orgId", "number");
CREATE INDEX "Invoice_clientId_idx" ON "Invoice" ("clientId");
CREATE INDEX "LineItem_invoiceId_idx" ON "LineItem" ("invoiceId");
CREATE INDEX "Payment_invoiceId_idx" ON "Payment" ("invoiceId");
CREATE INDEX "Client_orgId_idx" ON "Client" ("orgId");
CREATE INDEX "Product_orgId_idx" ON "Product" ("orgId");
CREATE INDEX "RecurringRule_orgId_idx" ON "RecurringRule" ("orgId");
CREATE INDEX "Membership_orgId_idx" ON "Membership" ("orgId");
CREATE INDEX "User_orgId_idx" ON "User" ("orgId");
CREATE INDEX "Notification_orgId_createdAt_idx" ON "Notification" ("orgId", "createdAt");
CREATE INDEX "AuditLog_orgId_createdAt_idx" ON "AuditLog" ("orgId", "createdAt");
