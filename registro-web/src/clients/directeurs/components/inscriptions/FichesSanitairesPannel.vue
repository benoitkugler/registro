<template>
  <v-card
    v-if="data != null"
    title="Analyser les fiches sanitaires"
    max-width="1000px"
    class="mx-auto"
  >
    <v-card-text>
      <v-table>
        <tr>
          <th class="text-left">Participant</th>
          <th>Statut de la fiche</th>
          <th>Difficultés de santé</th>
          <th>Allergies alimentaires</th>
          <th>Traitement médical</th>
        </tr>
        <tr v-for="participant in data" :title="participant.Personne">
          <td class="py-2">{{ participant.Personne }}</td>
          <td class="px-2 text-center">
            <v-chip
              size="small"
              :color="color(participant)"
              :prepend-icon="
                participant.State == FichesanitaireState.NoFiche
                  ? undefined
                  : 'mdi-download'
              "
              @click="
                participant.State == FichesanitaireState.NoFiche
                  ? null
                  : downloadOneFiche(participant.IdParticipant)
              "
              >{{ FichesanitaireStateLabels[participant.State] }}
            </v-chip>
          </td>
          <td class="px-2 text-center">
            <FicheSanitaireFieldChip
              :state="participant.State"
              :value="participant.Fiche.DifficultesSante"
            ></FicheSanitaireFieldChip>
          </td>
          <td class="px-2 text-center">
            <FicheSanitaireFieldChip
              :state="participant.State"
              :value="participant.Fiche.AllergiesAlimentaires"
            ></FicheSanitaireFieldChip>
          </td>
          <td class="px-2 text-center">
            <FicheSanitaireFieldChip
              :state="participant.State"
              :value="participant.Fiche.TraitementMedical"
            ></FicheSanitaireFieldChip>
          </td>
        </tr>
      </v-table>
    </v-card-text>
  </v-card>
  <v-skeleton-loader v-else type="card"></v-skeleton-loader>
</template>

<script lang="ts" setup>
import { ref, onMounted } from "vue";
import { controller } from "../../logic/logic";
import {
  FichesanitaireState,
  FichesanitaireStateLabels,
  type FicheSanitaireExt,
  type IdParticipant,
  type PublicFile,
} from "../../logic/api";
import { Formatters, saveBlobAsFile } from "@/utils";
import FicheSanitaireFieldChip from "./FicheSanitaireFieldChip.vue";

const props = defineProps<{}>();

onMounted(loadFiches);

const data = ref<FicheSanitaireExt[] | null>(null);
async function loadFiches() {
  const res = await controller.ParticipantsGetFichesSanitaires();
  if (res === undefined) return;
  data.value = res || [];
}

function color(f: FicheSanitaireExt) {
  return Formatters.colorFichesanitaireState(f.State);
}

async function downloadOneFiche(idParticipant: IdParticipant) {
  const res = await controller.ParticipantsDownloadFicheSanitaire({
    idParticipant,
  });
  if (res === undefined) return;
  controller.showMessage("Fiche sanitaire téléchargée avec succès.");
  saveBlobAsFile(res.blob, res.filename);
}
</script>
