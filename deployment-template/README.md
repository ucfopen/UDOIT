# Canvas Deployment Setup

## 1. Create the stack

1. Download the UDoIt AWS template
2. Go to the AWS CloudFormation Console
3. Click `Create stack` and select `With new resources (standard)`
4. In the Create stack page, select `Choose an existing template` and `Upload a template file`. When choosing the file, select the UDoIt AWs template that you have downloaded. Click Next.
5. In Specify stack details page, enter a new Stack name. This will be important to remember as it would also be used for updates and deletions for your instance of UDoIt.
6. In the Create Stack page, under `Capabilities`, acknowledge that CloudFormation creates
   IAM resources, and submit the stack. Wait for `CREATE_COMPLETE`; if it fails,
   check the stack **Events** for the reason.
7. In Review and create page, click Submit

8. Open the stack's **Outputs**. Copy `BaseUrl`, the public UDOIT address.
   Keep the CloudFormation stack open; you will update it after creating the
   Canvas keys.

## 2. Create the Canvas developer keys

Follow the API and LTI developer key sections of
[Installing UDOIT in Canvas](../INSTALL_CANVAS.md#create-an-api-developer-key).
Use the stack's `BaseUrl` wherever the guide says `<YOUR_UDOIT_BASE_URL>`. 
Record the **API** key's client ID and secret for the next steps. The separate
**LTI** key's client ID is needed when installing the tool in Canvas. Do not
run the local `make ins-mysql` command in the Canvas guide: it does not connect
to this stack's private database.

## 3. Store the Canvas API secret

1. In the stack's **Outputs**, find `SecretsArn`. Open that secret in AWS
   Secrets Manager in the same account and region as the stack.
2. Under **Secret value**, choose **Retrieve secret value**, then **Edit**.
   Enter the Canvas **API** developer key secret as the value of
   `INSTITUTION_API_CLIENT_SECRET`.
3. Save the secret. Keep secret values out of the template, stack parameters,
   and logs.

## 4. Add the institution

1. In CloudFormation, select the stack and choose **Update**, using the current
   template.
2. Under **Canvas institution setup**, enter:
   - `InstitutionName`: your institution's name.
   - `InstitutionCanvasDomain`: the Canvas domain used by the institution,
     such as `myschool.instructure.com`, without `https://` or a trailing slash.
   - `InstitutionCanvasVanityDomain`: an alternate Canvas domain, if used;
     otherwise leave it blank.
   - `InstitutionCanvasAccountId`: the Canvas account ID.
   - `InstitutionApiClientId`: the numeric **API** developer key client ID.
3. Submit the update, acknowledging IAM changes if prompted. Wait for the stack
   update and ECS deployment to complete.

## 5. Install the tool in Canvas

Follow the [Canvas install steps](../INSTALL_CANVAS.md#install-the-app) using
the **LTI** developer key client ID. Launch UDOIT from Canvas.

Scans can time out after CloudFront waits 120 seconds for a response or between
response packets. Background scanning is not included in this test deployment.

## Changing display settings

Some settings, such as the default language, date format, colors, and tool
names, are stored in AWS Systems Manager Parameter Store:

1. In the stack's CloudFormation **Outputs**, find `SettingsPath`. Open
   **Systems Manager** > **Parameter Store** in the same AWS region and
   find the parameters under that path.
2. Select a setting and choose **Edit**. Its description explains its purpose
   and whether it is managed by the stack. Do not manually edit `APP_LMS`,
   `BASE_URL`, or `JWK_BASE_URL`.
3. Save your change. In **ECS**, open the stack's cluster and service, choose
   **Update service**, and select **Force new deployment**. New tasks load the
   updated settings.

CloudFormation may restore a stack-managed value during an update. Do not edit
the generated values in the UDOIT secret; changing its encryption key without
re-encrypting existing data can make that data unreadable.

## Updating UDOIT

1. Choose a published UDOIT container image URI, for example
   `ghcr.io/ucfopen/udoit:v1.2.3`. This version is only an example; use an
   image that is actually published.
2. Update the stack using either option:

   - **AWS Console:** In CloudFormation, select the stack and choose **Update**.
     Use the current template, enter the new URI for `UdoitImage`, and complete
     the update.
   - **AWS CLI:** From the `deployment-test` folder, run:

     ```bash
     aws cloudformation deploy \
       --template-file aws-template.yaml \
       --stack-name YOUR-STACK-NAME \
       --parameter-overrides UdoitImage=YOUR-IMAGE-URI \
       --capabilities CAPABILITY_IAM
     ```

     Replace `YOUR-STACK-NAME` and `YOUR-IMAGE-URI` with your stack name and
     chosen image URI. Leave `CAPABILITY_IAM` as written; it acknowledges that
     the template can manage IAM permissions. Make sure the AWS CLI is signed
     in to the correct account and region.
3. Check that the stack update and ECS deployment succeed, then test UDOIT.

## Removing the deployment

In CloudFormation, select the stack and choose **Delete**. This deletes the
database, its automated backups, and the stack's generated UDOIT secrets.
