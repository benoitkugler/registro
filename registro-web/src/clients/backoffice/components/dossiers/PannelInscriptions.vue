<template>
  <v-card
    title="Inscriptions à valider"
    :subtitle="`${displayed.length} / ${data.length} visibles`"
    class="ma-2"
  >
    <template #append>
      <v-select
        density="comfortable"
        label="Filtre"
        hide-details
        class="mx-2"
        v-model="restrictToAStatuerAndInvalid"
        :items="[
          { title: 'Toutes', value: false },
          { title: 'Profils limites à valider', value: true },
        ]"
      >
      </v-select>

      <v-text-field
        density="comfortable"
        width="300"
        prepend-inner-icon="mdi-magnify"
        label="Rechercher"
        hide-details
        v-model="search"
        clearable
        @click:clear="search = ''"
      ></v-text-field>

      <v-divider vertical thickness="1" class="mx-2"></v-divider>

      <v-btn prepend-icon="mdi-layers-search" @click="showDoublons = true"
        >Doublons</v-btn
      >
    </template>
    <v-card-text>
      <v-skeleton-loader v-if="isLoading"></v-skeleton-loader>
      <div class="text-center font-italic" v-else-if="!data.length">
        Il n'y a aucune inscription à valider.
      </div>
      <div v-else>
        <InscriptionRow
          class="my-1"
          :user="null"
          v-for="(insc, i) in currentPage"
          :key="i"
          :inscription="insc"
          @identifie="(v) => identifie(insc.Dossier.Id, v)"
          @valide="
            (v) =>
              (inscToValid = {
                inscription: insc,
                participants: v === undefined ? undefined : [v],
              })
          "
          @merge="inscToMerge = insc.Dossier.Id"
          @delete="deleteInsc(insc)"
          @delete-participant="
            (idParticipant) => deleteParticipant(insc.Dossier.Id, idParticipant)
          "
          :api="{
            SearchSimilaires:
              controller.InscriptionsSearchSimilaires.bind(controller),
            SelectPersonne: controller.SelectPersonne.bind(controller),
          }"
        ></InscriptionRow>
        <v-pagination
          v-if="data.length"
          :length="pagesCount"
          v-model="currentPageIndex"
        ></v-pagination>
      </div>
    </v-card-text>

    <!-- merge dialog -->
    <v-dialog
      :model-value="inscToMerge != null"
      @update:model-value="inscToMerge = null"
      max-width="600px"
    >
      <MergeCard
        v-if="inscToMerge != null"
        :from="inscToMerge"
        @merge="mergeDossier"
      ></MergeCard>
    </v-dialog>

    <!-- preview valid -->
    <v-dialog
      :model-value="inscToValid != null"
      @update:model-value="inscToValid = null"
      max-width="1000px"
    >
      <CardValide
        v-if="inscToValid"
        :inscription="inscToValid.inscription"
        :id-participants="inscToValid.participants"
        @valide="valideInscription"
      ></CardValide>
    </v-dialog>

    <!-- doublons -->
    <v-dialog v-model="showDoublons" max-width="800px">
      <DoublonsParticipantsCard></DoublonsParticipantsCard>
    </v-dialog>
  </v-card>
</template>

<script setup lang="ts">
import { onMounted, computed, ref, watch } from "vue";
import { controller } from "../../logic/logic";
import {
  StatutParticipant,
  type DossiersMergeIn,
  type IdDossier,
  type IdentTarget,
  type IdParticipant,
  type InscriptionExt,
} from "../../logic/api";
import InscriptionRow from "../../../../components/inscriptions/InscriptionRow.vue";
import { normalize, Personnes, Camps, Participants, round } from "@/utils";
import MergeCard from "./MergeCard.vue";
import DoublonsParticipantsCard from "./DoublonsParticipantsCard.vue";

const props = defineProps<{
  initialDossier: IdDossier | undefined;
}>();

const emit = defineEmits<{
  (e: "goTo", id: IdDossier): void;
  (e: "empty"): void;
}>();

const isLoading = ref(false);

onMounted(async () => {
  await fetchInscriptions();
  if (!data.value.length) {
    emit("empty");
  }
  if (props.initialDossier !== undefined) {
    // ensure item is visible by tweaking search
    const dossier = data.value.find(
      (d) => d.Dossier.Id == props.initialDossier,
    );
    if (dossier === undefined) return;
    search.value = idSearch(props.initialDossier);
  }
});

const data = ref<InscriptionExt[]>([]);

async function fetchInscriptions() {
  isLoading.value = true;
  const res = await controller.InscriptionsGet();
  isLoading.value = false;
  if (res === undefined) return;
  data.value = res || [];
}

function idSearch(id: IdDossier) {
  return `id:${id}`;
}
function isIDSearch(s: string) {
  if (s.startsWith("id:")) {
    const n = Number(s.substring(3));
    if (Number.isInteger(n)) return n as IdDossier;
  }
  return null;
}

const search = ref("");
// n'affiche que les dossiers contenant au moins un participant
// à statuer, avec un profil limite (as hint)
const restrictToAStatuerAndInvalid = ref(false);
const displayed = computed(() => {
  const idToShow = isIDSearch(search.value);
  if (idToShow !== null) {
    return data.value.filter((insc) => insc.Dossier.Id == idToShow);
  }

  const pattern = normalize(search.value);
  return data.value.filter((insc) => {
    return (
      (Personnes.match(insc.Responsable, pattern) ||
        insc.Participants?.some(
          (p) =>
            Personnes.match(p.Personne, pattern) ||
            Camps.match(p.Camp, pattern),
        )) &&
      (!restrictToAStatuerAndInvalid.value ||
        insc.Participants?.some((p) =>
          Participants.requiresAttention(
            p,
            (insc.StatutHints || {})[p.Participant.Id],
          ),
        ))
    );
  });
});
const pageSize = 8;
const pagesCount = computed(() => Math.ceil(displayed.value.length / pageSize));
const currentPageIndex = ref(1);
const currentPage = computed(() =>
  displayed.value.slice(
    (currentPageIndex.value - 1) * pageSize,
    currentPageIndex.value * pageSize,
  ),
);

// ensure currentPageIndex stays valid
watch(
  () => displayed.value.length,
  () => {
    if (currentPageIndex.value >= pagesCount.value) {
      currentPageIndex.value = pagesCount.value;
    } else if (currentPageIndex.value == 0 && pagesCount.value) {
      currentPageIndex.value = 1;
    }
  },
);

async function identifie(id: IdDossier, target: IdentTarget) {
  const res = await controller.InscriptionsIdentifiePersonne({
    IdDossier: id,
    Target: target,
  });
  if (res === undefined) return;

  controller.showMessage("Profil identifié avec succès.");
  const index = data.value.findIndex((insc) => insc.Dossier.Id == id);
  data.value[index] = res;
}

const inscToValid = ref<{
  inscription: InscriptionExt;
  participants?: IdParticipant[];
} | null>(null);

async function valideInscription(
  statuts: Record<IdParticipant, StatutParticipant>,
  sendMail: boolean,
) {
  if (!inscToValid.value) return;
  const id = inscToValid.value.inscription.Dossier.Id;
  inscToValid.value = null;
  const res = await controller.InscriptionsValide({
    IdDossier: id,
    Statuts: statuts,
    SendMail: sendMail,
  });
  if (res === undefined) return;

  if (res.IsValidated) {
    controller.showMessage("Statut pris en compte avec succès.", "", {
      title: "Aller au dossier",
      action: () => emit("goTo", id),
    });

    // delete from this view
    data.value = data.value.filter((val) => val.Dossier.Id != id);
  } else {
    controller.showMessage("Statut pris en compte avec succès.");
    // just update the data
    const index = data.value.findIndex((insc) => insc.Dossier.Id == id);
    data.value[index] = res;
  }
}

async function deleteInsc(insc: InscriptionExt) {
  const res = await controller.DossiersDelete({ id: insc.Dossier.Id });
  if (res === undefined) return;

  controller.showMessage("Inscription supprimée avec succès.");

  // delete from this view
  data.value = data.value.filter((val) => val.Dossier.Id != insc.Dossier.Id);
}

async function deleteParticipant(idDossier: IdDossier, id: IdParticipant) {
  const res = await controller.ParticipantsDelete({ id, notifyDirecteur: false });
  if (res === undefined) return;

  controller.showMessage("Participant supprimé avec succès.");

  // delete from this view
  const dossier = data.value.find((val) => val.Dossier.Id == idDossier)!;
  dossier.Participants = (dossier.Participants || []).filter(
    (p) => p.Participant.Id != id,
  );
}

const inscToMerge = ref<IdDossier | null>(null);
async function mergeDossier(args: DossiersMergeIn) {
  inscToMerge.value = null;
  const res = await controller.DossiersMerge(args);
  if (res === undefined) return;

  controller.showMessage("Inscriptions fusionnées avec succès.");
  // reset the view
  fetchInscriptions();
}

const showDoublons = ref(false);
</script>
