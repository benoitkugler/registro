<template>
  <v-card
    title="Détails du dossier"
    :subtitle="`Inscription ${Formatters.time(props.dossier.Dossier.Dossier.MomentInscription, true)}`"
  >
    <template v-slot:append>
      <v-btn
        v-if="props.dossier.Dossier.HasQuotientFamilialFile"
        :prepend-icon="
          Formatters.reviewStatus(
            props.dossier.Dossier.QuotientFamilialFile.ReviewStatus,
          ).icon
        "
        :color="
          Formatters.reviewStatus(
            props.dossier.Dossier.QuotientFamilialFile.ReviewStatus,
          ).color
        "
        variant="outlined"
        @click="showQuotientFamilialFile = true"
        >Attestation de quotient familial</v-btn
      >
      <v-divider thickness="1" vertical class="mx-2"></v-divider>
      <v-btn
        @click="
          participantToCreate = {
            IdCamp: 0 as IdCamp,
            IdPersonne: 0 as IdPersonne,
            IdDossier: props.dossier.Dossier.Dossier.Id,
          }
        "
      >
        <template v-slot:prepend>
          <v-icon color="green">mdi-plus</v-icon>
        </template>
        Créer un participant</v-btn
      >
    </template>
    <v-card-text>
      <v-row>
        <v-col cols="3">
          <DossierEditCard
            :responsable="props.dossier.Dossier.Responsable"
            :dossier="props.dossier.Dossier.Dossier"
            @save="(v) => emit('updateDossier', v)"
          >
          </DossierEditCard>
        </v-col>
        <v-divider thickness="2" vertical></v-divider>
        <v-col v-if="!isLoading">
          <div class="my-1"></div>
          <DossierParticipantRow
            v-for="participant in props.dossier.Dossier.Participants"
            :participant="participant"
            :aide="
              (props.dossier.Dossier.Aides || {})[participant.Participant.Id]
            "
            :aides-files="props.dossier.Dossier.AidesFiles || {}"
            :aides-files-attente="props.dossier.Dossier.AidesFilesAttente || {}"
            :has-many-participants="
              (props.dossier.Dossier.Participants?.length || 0) > 1
            "
            v-model:structures="structures"
            @create-aide="(v) => emit('createAide', v)"
            @delete-aide="(v) => emit('deleteAide', v)"
            @update-aide="(v) => emit('updateAide', v)"
            @deleteFileAide="(v) => emit('deleteFileAide', v)"
            @uploadFileAide="(f, v) => emit('uploadFileAide', f, v)"
            @update="(p) => emit('updateParticipant', p)"
            @delete="
              (id, notifyDirecteur) =>
                emit('deleteParticipant', id, notifyDirecteur)
            "
            @expand="emit('expandParticipant', participant.Participant)"
          ></DossierParticipantRow>
        </v-col>
      </v-row>
    </v-card-text>

    <!-- participant create dialog -->
    <v-dialog
      v-if="participantToCreate != null"
      :model-value="participantToCreate != null"
      @update:model-value="participantToCreate = null"
      max-width="600px"
    >
      <v-card title="Créer et ajouter un participant">
        <v-card-text>
          <v-row>
            <v-col cols="12">
              <SelectCamp
                label="Camp"
                :camps="props.camps"
                v-model="participantToCreate.IdCamp"
              ></SelectCamp>
            </v-col>
            <v-col cols="12">
              <SelectPersonne
                label="Personne"
                initial-personne=""
                v-model="participantToCreate.IdPersonne"
                :api="{
                  SelectPersonne: controller.SelectPersonne.bind(controller),
                }"
              ></SelectPersonne>
            </v-col>
          </v-row>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn
            color="green"
            :disabled="
              participantToCreate.IdPersonne == 0 ||
              participantToCreate.IdCamp == 0
            "
            @click="
              emit('createParticipant', participantToCreate);
              participantToCreate = null;
            "
            >Ajouter</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- validation du fichier QF -->
    <v-dialog v-model="showQuotientFamilialFile" max-width="800px">
      <QuotientFamilialCard
        :dossier="props.dossier"
        @validate="
          (v) => {
            emit('validateQuotientFamilial', v);
            showQuotientFamilialFile = false;
          }
        "
      ></QuotientFamilialCard>
    </v-dialog>
  </v-card>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import {
  type Aide,
  type AidesCreateIn,
  type CampItem,
  type Dossier,
  type DossierDetails,
  type IdAide,
  type IdCamp,
  type IdParticipant,
  type IdPersonne,
  type Participant,
  type ParticipantsCreateIn,
  type QuotientFamilialValidateIn,
  type Structureaides,
} from "../../../../logic/api";
import DossierEditCard from "./DossierEditCard.vue";
import QuotientFamilialCard from "./QuotientFamilialCard.vue";
import DossierParticipantRow from "./DossierParticipantRow.vue";
import { controller } from "@/clients/backoffice/logic/logic";
import { Formatters } from "@/utils.ts";

const props = defineProps<{
  dossier: DossierDetails;
  camps: CampItem[];
}>();

const emit = defineEmits<{
  (e: "updateDossier", dossier: Dossier): void;
  // participants
  (e: "createParticipant", participant: ParticipantsCreateIn): void;
  (e: "updateParticipant", participant: Participant): void;
  (e: "deleteParticipant", id: IdParticipant, notifyDirecteur: boolean): void;
  (e: "expandParticipant", participant: Participant): void;
  // aides
  (e: "createAide", args: AidesCreateIn): void;
  (e: "updateAide", aide: Aide): void;
  (e: "deleteAide", id: IdAide): void;
  (e: "deleteFileAide", id: IdAide): void;
  (e: "uploadFileAide", f: File, id: IdAide): void;
  // attestation de quotient familial
  (e: "validateQuotientFamilial", args: QuotientFamilialValidateIn): void;
}>();

const participantToCreate = ref<ParticipantsCreateIn | null>(null);

onMounted(loadStructureaides);

// ensure [structures] is properly loaded
const isLoading = ref(true);
const structures = ref<NonNullable<Structureaides>>({});
async function loadStructureaides() {
  const res = await controller.StructureaidesGet();
  if (res === undefined) return;
  isLoading.value = false;
  structures.value = res || {};
}

const showQuotientFamilialFile = ref(false);
</script>
