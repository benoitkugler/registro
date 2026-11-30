<template>
  <v-row>
    <!-- identité -->
    <v-col align-self="center" cols="3">
      <v-list-item :subtitle="Camps.label(props.participant.Camp)">
        <template #prepend>
          <v-icon
            :color="
              Formatters.statutParticipant(props.participant.Participant.Statut)
                .color
            "
            :icon="
              Formatters.statutParticipant(props.participant.Participant.Statut)
                .icon
            "
          ></v-icon>
        </template>
        <template #title>
          <v-list-item-title>
            <a
              href="/camps"
              @click.prevent="goToParticipant(props.participant.Participant)"
            >
              {{ Personnes.label(props.participant.Personne) }}
            </a>
          </v-list-item-title>
        </template>
      </v-list-item>
    </v-col>
    <!-- options sur le prix -->
    <v-col align-self="center" cols="2" class="text-center">
      <v-menu
        :disabled="campNoOption"
        :close-on-content-click="false"
        v-model="showMenuOption"
      >
        <template #activator="{ props: menuProps }">
          <v-card
            v-bind="menuProps"
            :elevation="campNoOption ? 0 : 1"
            color="grey-lighten-2"
          >
            <v-card-text class="py-1 px-1">
              <div v-if="campNoOption">Camp sans option</div>
              <div v-else>
                {{
                  props.participant.Participant.QuotientFamilial
                    ? `QF ${props.participant.Participant.QuotientFamilial}.`
                    : "Pas de QF."
                }}
                <br />
                {{ formatOption(props.participant.Participant.OptionPrix) }}
              </div>
            </v-card-text>
          </v-card>
        </template>
        <ParticipantOptionPrix
          :camp="props.participant.Camp"
          :option-camp="props.participant.CampOption"
          :option-and-qf="{
            options: props.participant.Participant.OptionPrix,
            quotientFamilial: props.participant.Participant.QuotientFamilial,
          }"
          @update="
            (oq) => {
              props.participant.Participant.OptionPrix = oq.options;
              props.participant.Participant.QuotientFamilial =
                oq.quotientFamilial;
              showMenuOption = false;
              emit('update', props.participant.Participant);
            }
          "
        ></ParticipantOptionPrix>
      </v-menu>
    </v-col>
    <!-- aides -->
    <v-col align-self="center" class="text-center">
      <v-chip
        v-if="justificatifAttente"
        class="my-1"
        label
        color="orange"
        prepend-icon="mdi-file-document"
        :href="endpoints.LoadDocument(justificatifAttente.Key)"
        target="_blank"
      >
        Justificatif en attente
      </v-chip>
      <v-chip v-else-if="!props.aide" label>Aucune aide</v-chip>
      <v-chip
        v-else
        label
        class="my-1"
        prepend-icon="mdi-cash-plus"
        color="green"
        @click="aideToUpdate = props.aide"
      >
        <template #close>
          <v-icon
            icon="mdi-close-circle"
            @click.stop="aideToRemove = props.aide"
          />
        </template>
        {{ structures[props.aide.IdStructureaide].Nom }} :
        {{ Formatters.montant(props.aide.Valeur) }}
      </v-chip>
    </v-col>
    <!-- remises -->
    <v-col align-self="center" class="text-center" cols="3">
      <RemisesChip
        :remises="props.participant.Participant.Remises"
        @update="
          (remises) => {
            props.participant.Participant.Remises = remises;
            emit('update', props.participant.Participant);
          }
        "
      ></RemisesChip>
    </v-col>
    <!-- actions -->
    <v-col align-self="center" cols="auto">
      <v-menu location="left">
        <template #activator="{ props: menuProps }">
          <v-btn
            v-bind="menuProps"
            icon="mdi-dots-vertical"
            size="small"
          ></v-btn>
        </template>
        <v-list density="comfortable">
          <v-list-item
            :disabled="!!props.aide"
            title="Ajouter une aide"
            prepend-icon="mdi-cash-plus"
            @click="
              aideToCreate = {
                IdParticipant: props.participant.Participant.Id,
                IdStructure: 0 as IdStructureaide,
              }
            "
          ></v-list-item>
          <v-divider></v-divider>
          <v-list-item
            v-if="props.hasManyParticipants"
            prepend-icon="mdi-arrow-expand"
            title="Étendre les options et remises"
            subtitle="... au reste du dossier"
            @click="emit('expand')"
          ></v-list-item>
          <v-divider></v-divider>
          <v-list-item
            title="Supprimer"
            prepend-icon="mdi-delete"
            @click="showConfirmeDelete = true"
          ></v-list-item>
        </v-list>
      </v-menu>
    </v-col>

    <!-- suppression participant -->
    <DeleteParticipantDialog
      v-model="showConfirmeDelete"
      :participant="props.participant"
      :camp="props.participant.Camp"
      @delete="
        (notifyDirecteur) =>
          emit('delete', props.participant.Participant.Id, notifyDirecteur)
      "
    ></DeleteParticipantDialog>

    <!-- liste des structures  -->
    <v-dialog v-model="showStructureaides" max-width="650px">
      <StructuresPannel v-model="structures"> </StructuresPannel>
    </v-dialog>

    <!-- création aide -->
    <v-dialog
      v-if="aideToCreate != null"
      :model-value="aideToCreate != null"
      @update:model-value="aideToCreate = null"
      width="600px"
    >
      <v-card title="Ajouter une aide extérieure">
        <template #append>
          <v-btn
            @click="showStructureaides = true"
            prepend-icon="mdi-view-list"
          >
            Structures</v-btn
          >
        </template>
        <v-card-text>
          <v-select
            variant="outlined"
            density="comfortable"
            label="Structure"
            :items="structureItems"
            :model-value="
              aideToCreate.IdStructure == 0 ? null : aideToCreate.IdStructure
            "
            @update:model-value="(v) => (aideToCreate!.IdStructure = v)"
          ></v-select>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn
            color="green"
            @click="
              emit('createAide', aideToCreate);
              aideToCreate = null;
            "
            :disabled="aideToCreate.IdStructure == 0"
            >Créer</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- edition aide -->
    <v-dialog
      v-if="aideToUpdate != null"
      :model-value="aideToUpdate != null"
      @update:model-value="aideToUpdate = null"
      max-width="800px"
    >
      <AideEditCard
        :aide="aideToUpdate"
        :file="aidesFiles[aideToUpdate.Id]"
        :structures="structures"
        :participant="props.participant"
        @show-structureaides="showStructureaides = true"
        @save="
          (aide) => {
            emit('updateAide', aide);
            aideToUpdate = null;
          }
        "
        @deleteFile="emit('deleteFileAide', aideToUpdate.Id)"
        @uploadFile="(f) => emit('uploadFileAide', f, aideToUpdate!.Id)"
      ></AideEditCard>
    </v-dialog>

    <!-- suppression aide -->
    <v-dialog
      v-if="aideToRemove != null"
      :model-value="aideToRemove != null"
      @update:model-value="aideToRemove = null"
      max-width="600px"
    >
      <v-card title="Supprimer l'aide">
        <v-card-text>
          Confirmez-vous la suppression de l'aide extérieure ? <br />

          Attention, cette opération est irréversible.
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn
            color="red"
            @click="
              emit('deleteAide', aideToRemove.Id);
              aideToRemove = null;
            "
            >Supprimer</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-row>
</template>

<script setup lang="ts">
import {
  OptionPrixKind,
  type Aide,
  type AidesCreateIn,
  type IdAide,
  type IdParticipant,
  type IdStructureaide,
  type OptionPrixParticipant,
  type Participant,
  type PublicFile,
  type PublicParticipantCamp,
  type Structureaides,
} from "@/clients/backoffice/logic/api";
import { Camps, endpoints, Formatters, Personnes } from "@/utils";
import { computed, ref } from "vue";
import ParticipantOptionPrix from "./ParticipantOptionPrix.vue";
import RemisesChip from "./RemisesChip.vue";
import AideEditCard from "./AideEditCard.vue";
import { goToParticipant } from "@/clients/backoffice/plugins/router";
import StructuresPannel from "../StructuresPannel.vue";
import DeleteParticipantDialog from "../../../DeleteParticipantDialog.vue";

const props = defineProps<{
  participant: PublicParticipantCamp;
  aide: Aide | null | undefined;
  aidesFiles: Record<IdAide, PublicFile>;
  aidesFilesAttente: Record<IdParticipant, PublicFile>;
  hasManyParticipants: boolean;
}>();

const structures = defineModel<NonNullable<Structureaides>>("structures", {
  required: true,
});

const emit = defineEmits<{
  (e: "update", participant: Participant): void;
  (e: "delete", id: IdParticipant, notifyDirecteur: boolean): void;
  (e: "createAide", args: AidesCreateIn): void;
  (e: "updateAide", aide: Aide): void;
  (e: "deleteAide", id: IdAide): void;
  (e: "deleteFileAide", id: IdAide): void;
  (e: "uploadFileAide", f: File, id: IdAide): void;
  (e: "expand"): void;
}>();

const justificatifAttente = computed<PublicFile | undefined>(
  () => props.aidesFilesAttente[props.participant.Participant.Id],
);

const campNoOption = computed(
  () =>
    props.participant.CampOption.Active == OptionPrixKind.NoOption &&
    !Camps.isQuotientFamilialActive(props.participant.CampQuotientFamilial),
);

function formatOption(opt: OptionPrixParticipant) {
  switch (props.participant.CampOption.Active) {
    case OptionPrixKind.NoOption:
      return "Séjour sans option";
    case OptionPrixKind.PrixJour:
      const count = opt.Jour?.length || 0;
      if (count == 0) return "Présent tous les jours";
      return `Présent ${count} jour${count > 1 ? "s" : ""}`;
    case OptionPrixKind.PrixAge:
      return "Prix selon l'âge";
  }
}

const showMenuOption = ref(false);
const showConfirmeDelete = ref(false);

const structureItems = computed(() =>
  Object.values(structures.value)
    .map((s) => ({ value: s.Id, title: s.Nom }))
    .sort((a, b) => a.title.localeCompare(b.title)),
);
const aideToCreate = ref<AidesCreateIn | null>(null);
const aideToUpdate = ref<Aide | null>(null);
const aideToRemove = ref<Aide | null>(null);

const showStructureaides = ref(false);
</script>
