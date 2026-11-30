<template>
  <v-dialog v-model="open" max-width="600px">
    <v-card title="Supprimer le participant">
      <v-card-text>
        Confirmez-vous la suppression du participant
        <b>{{ Personnes.label(props.participant.Personne) }}</b> ? <br />
        <br />

        Attention, cette opération est irréversible.

        <v-checkbox
          v-if="canNotify"
          class="mt-2"
          v-model="notifyDirecteur"
          density="compact"
          hide-details
          label="Notifier le directeur par mail"
        ></v-checkbox>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn color="red" @click="confirm">Supprimer</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import {
  StatutParticipant,
  type Date_,
  type Int,
} from "@/clients/backoffice/logic/api";
import { Camps, Personnes } from "@/utils";

/** Nombre de jours avant le début du séjour pour cocher par défaut la notification au directeur. */
const NOTIFY_DIRECTEUR_DEFAULT_DAYS = 7;

interface DeleteParticipant {
  Participant: { Statut: StatutParticipant };
  Personne: { Nom: string; Prenom: string };
}

interface CampLike {
  Nom: string;
  DateDebut: Date_;
  Duree: Int;
}

const open = defineModel<boolean>({ required: true });

const props = defineProps<{
  participant: DeleteParticipant;
  camp: CampLike;
}>();

const emit = defineEmits<{
  (e: "delete", notifyDirecteur: boolean): void;
}>();

const canNotify = computed(
  () => props.participant.Participant.Statut == StatutParticipant.Inscrit,
);

const notifyDirecteur = ref(false);
watch(
  open,
  (isOpen) => {
    notifyDirecteur.value =
      isOpen &&
      canNotify.value &&
      Camps.startBefore(props.camp, NOTIFY_DIRECTEUR_DEFAULT_DAYS);
  },
  { immediate: true },
);

function confirm() {
  emit("delete", notifyDirecteur.value);
  open.value = false;
}
</script>
