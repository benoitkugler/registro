-- v0.13.2
-- Allergies alimentaires déclarées dans le formulaire d'inscription.
-- Le libellé correspondant est recopié dans la fiche sanitaire lors de la confirmation.

BEGIN;

ALTER TABLE inscription_participants
    ADD COLUMN allergiesalimentaires boolean NOT NULL DEFAULT false;
ALTER TABLE inscription_participants
    ALTER COLUMN allergiesalimentaires DROP DEFAULT;

COMMIT;
