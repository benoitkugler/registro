<template>
  <v-card
    class="mx-auto text-start"
    title="Enregistrer rapidement un justificatif depuis votre téléphone"
    subtitle="Vous pouvez installez ce site sur Android ou utilisez un raccourci sur iPhone"
    prepend-icon="mdi-lightbulb-on-outline"
  >
    <v-card-text>
      <v-row>
        <v-col cols="12" md="6">
          <div class="d-flex align-center mb-3">
            <v-icon size="large" class="mr-2">mdi-android</v-icon>
            <div class="text-h6">
              Android (installation de l'application web)
            </div>
          </div>
          <ol class="pl-5">
            <li>
              Ouvrez ce site dans Chrome.
              <v-row no-gutters justify="space-between">
                <v-col cols="auto">
                  <v-btn
                    variant="tonal"
                    prepend-icon="mdi-content-copy"
                    :disabled="!directeurUrl"
                    @click="copyDirecteurURL"
                  >
                    Copier le lien d'accès
                  </v-btn>
                </v-col>
                <v-col cols="auto">
                  <v-btn
                    variant="tonal"
                    prepend-icon="mdi-qrcode"
                    :disabled="!directeurUrl"
                    @click="showQRCode = true"
                  >
                    Afficher le QR code
                  </v-btn>
                </v-col>
              </v-row>
            </li>
            <li>
              Cliquez sur « Ajouter à l'écran d'accueil » ou « Installer
              l'application ».
              <v-img :src="installation_compta"></v-img>
            </li>

            <li>
              Connectez-vous depuis l'icône installée sur l'écran d'accueil du
              téléphone.
            </li>
            <li>
              Depuis Photos ou Fichiers, sélectionnez un justificatif puis
              <b>Partager</b> → <b>Comptabilité des séjours</b>.
            </li>
            <li>
              Le fichier s'ouvre sur l'écran des enregistrements : vous pouvez
              créer un nouvel enregistrement ou l'associer à un enregistrement
              existant.
            </li>
          </ol>
        </v-col>

        <v-col cols="12" md="6">
          <div class="d-flex align-center mb-3">
            <v-icon size="large" class="mr-2">mdi-apple</v-icon>
            <div class="text-h6">iPhone (Raccourcis Apple)</div>
          </div>
          <ol class="pl-5">
            <li>
              Copiez l'adresse de téléversement ci-dessous : elle sera demandée
              lors de l'installation du raccourci.
              <div class="mt-2 mb-2 text-center">
                <v-btn
                  variant="tonal"
                  prepend-icon="mdi-content-copy"
                  :disabled="!directUploadLink"
                  @click="copyUploadURL"
                >
                  Copier l'adresse de téléversement
                </v-btn>
              </div>
            </li>
            <li>
              Installez le raccourci :
              <div class="mt-2 mb-2 text-center">
                <v-btn
                  :href="isAppleDevice ? APPLE_SHORTCUT_URL : undefined"
                  target="_blank"
                  color="primary"
                  prepend-icon="mdi-download"
                  :disabled="!isAppleDevice"
                >
                  Installer le raccourci
                </v-btn>
              </div>
            </li>

            <li>
              Depuis Photos ou Fichiers, partagez un justificatif avec le
              raccourci <b>Comptabilité des séjours</b>: il est enregistré
              directement comme nouvel enregistrement.
            </li>
          </ol>
        </v-col>
      </v-row>
    </v-card-text>
  </v-card>

  <v-dialog v-model="showQRCode" max-width="500">
    <v-card class="text-start" title="Lien d'accès à la comptabilité">
      <v-card-text>
        <p class="mb-4">
          Scannez ce QR code avec l'appareil photo de votre téléphone pour
          ouvrir votre espace Comptabilité.
        </p>
        <div class="d-flex justify-center">
          <QrcodeVue
            :value="directeurUrl"
            :size="256"
            :margin="2"
            level="M"
            render-as="svg"
          />
        </div>
      </v-card-text>
      <v-card-actions>
        <v-spacer></v-spacer>
        <v-btn color="primary" @click="showQRCode = false">Fermer</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts" setup>
import { computed, ref } from "vue";
import QrcodeVue from "qrcode.vue";
import { controller } from "../../logic/logic";
import installation_compta from "@/assets/installation_compta.jpg";
import { copyToClipboard } from "@/utils";

const props = defineProps<{
  directeurUrl: string;
  directUploadLink: string;
}>();

const showQRCode = ref(false);

// Shortcut: "Comptabilité des séjours" (Share Sheet / action extension)
// In: image or PDF (errors with "Aucun fichier à téléverser" if none).
// 1. Convert input to image.
// 2. UploadURL = text entered at import ("URL de téléversement").
// 3. POST multipart/form-data to UploadURL, field "justificatifs" = image.
// 4. Read "RedirectURL" from JSON response, then open it.
// Server contract: accept multipart field "justificatifs"; reply {"RedirectURL": "..."}.
const APPLE_SHORTCUT_URL =
  "https://www.icloud.com/shortcuts/5928299390a44a929675a96ed8c04123";

// iOS/iPadOS/macOS only: the Shortcuts link can't be installed elsewhere.
// iPadOS 13+ reports itself as "MacIntel", so also check for touch support.
const isAppleDevice = computed(() => {
  if (typeof navigator === "undefined") return false;
  const ua = navigator.userAgent;
  return (
    /iPhone|iPad|iPod|Macintosh/.test(ua) ||
    (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1)
  );
});

async function toClipboard(
  value: string,
  successMessage: string,
  errorMessage: string,
) {
  if (!value) return;
  try {
    copyToClipboard(value);
  } catch {
    console.log(value); // required on localhost in dev mode
    controller.showMessage(errorMessage, "error");
    return;
  }
  controller.showMessage(successMessage);
}

function copyDirecteurURL() {
  return toClipboard(
    props.directeurUrl,
    "Lien d'accès copié dans le presse-papier.",
    "Impossible de copier le lien d'accès.",
  );
}

function copyUploadURL() {
  return toClipboard(
    props.directUploadLink,
    "Adresse de dépôt copiée dans le presse-papier.",
    "Impossible de copier l'adresse de dépôt.",
  );
}
</script>
